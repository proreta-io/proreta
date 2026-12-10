package public

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"html/template"
	"log/slog"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/proreta-io/proreta/backend/internal/platform/clock"
	"github.com/proreta-io/proreta/backend/internal/platform/crypto"
	"github.com/proreta-io/proreta/backend/internal/platform/httpx"
	"github.com/proreta-io/proreta/backend/internal/platform/metrics"
	"github.com/proreta-io/proreta/backend/internal/statuspages"
)

//go:embed assets/status.css assets/templates.html
var assets embed.FS

var (
	stylesheet = mustRead("assets/status.css")
	// cssVersion busts caches of the long-lived stylesheet when it changes.
	cssVersion = func() string { s := sha256.Sum256(stylesheet); return hex.EncodeToString(s[:6]) }()
	templates  = template.Must(template.New("").ParseFS(assets, "assets/templates.html"))
	slugRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,62}$`)
)

func mustRead(name string) []byte {
	b, err := assets.ReadFile(name)
	if err != nil {
		panic(err)
	}
	return b
}

// Limits of one replica. Clients are keyed by IPv4 address or IPv6 /64.
//   - page views per client;
//   - password attempts per client (all attempts);
//   - wrong passwords per page: slows a guess spread over many addresses. Only failures count, so
//     successful unlocks and visitors with a valid cookie never use it; when it is exhausted, each
//     client still has a small reserve of its own wrong passwords on that page, so an attacker
//     cannot lock legitimate visitors out of the page.
const (
	viewRate          = 2.0 // per second on average
	viewBurst         = 60
	unlockPerIP       = 10 // per 15 minutes
	failuresPerPage   = 100
	reservePerVisitor = 3
	unlockWindow      = 15 * time.Minute
	maxLimiterKeys    = 50_000
	maxPasswordForm   = 4 << 10

	// Host mode: lookups of hosts not in the cache, per client and in total. There is no limit per
	// host: the page is served from memory, and a flood is already bounded per client by viewRate.
	hostMissRate     = 2.0 // per second on average, per client
	hostMissBurst    = 20
	unknownHostRate  = 50.0 // per second, all clients
	unknownHostBurst = 100
)

// Config are the renderer's settings.
type Config struct {
	// PublicURL is PRORETA_PUBLIC_URL, the origin of every link the renderer writes (badge, embed).
	PublicURL string
	// TrustedProxyHops is PRORETA_TRUSTED_PROXY_HOPS, for the client IP of the limits.
	TrustedProxyHops int
	CookieSecure     bool
	// CustomDomains turns on host mode (PRORETA_STATUS_PAGE_CUSTOM_DOMAINS): a request to a host that
	// is not an installation host is looked up as a customer's domain. Off, the Host is ignored.
	CustomDomains bool
	// InstallationHosts are the host names of the installation itself (the host of PublicURL and
	// PRORETA_STATUSPAGE_INSTALLATION_HOSTS); they keep the path routes under /status/<slug>.
	InstallationHosts []string
	// AbuseURL is PRORETA_ABUSE_URL, the "Report abuse" link of the footer on customer domains.
	AbuseURL string
}

// Deps are the collaborators of the handler.
type Deps struct {
	Source Source
	// Hosts maps a customer's host to a slug (host mode); nil uses Source when it implements HostSource.
	Hosts   HostSource
	Cookies *CookieSigner
	// Members decides access to members-only pages; nil uses Source when it implements MemberSource.
	Members MemberSource
	Clock   clock.Clock
	Logger  *slog.Logger
	// Registerer receives the renderer's metrics; nil keeps them unregistered.
	Registerer prometheus.Registerer
	// HTTPMetrics instruments every request by route template; nil skips it.
	HTTPMetrics *metrics.HTTP
}

type handler struct {
	cfg      Config
	cache    *Cache
	cookies  *CookieSigner
	members  MemberSource
	clock    clock.Clock
	log      *slog.Logger
	views    *Limiter
	unlockIP *Limiter
	// pageFails counts wrong passwords per page; reserve counts them per page and client.
	pageFails *Limiter
	reserve   *Limiter
	// argon is a semaphore: one password verification at a time per replica (64 MiB each).
	argon chan struct{}
	m     *rendererMetrics
	// Host mode; all nil when it is off.
	hostsOf HostClassifier
	hosts   *HostCache
	// hostMisses limits database lookups per client; unknownHosts limits the
	// lookups of hosts not in the cache, so random Host values cannot flood the database.
	hostMisses   *Limiter
	unknownHosts *Limiter
	path, custom http.Handler
}

type rendererMetrics struct {
	cache   *prometheus.CounterVec
	limited *prometheus.CounterVec
	unlocks *prometheus.CounterVec
	errors  prometheus.Counter
	// requests counts requests by mode (path, host); hostLookups the resolution of customer hosts.
	requests    *prometheus.CounterVec
	hostLookups *prometheus.CounterVec
}

func newMetrics(reg prometheus.Registerer) *rendererMetrics {
	m := &rendererMetrics{
		cache: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_statuspage_cache_lookups_total", Help: "Snapshot lookups by result (hit, miss).",
		}, []string{"result"}),
		limited: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_statuspage_rate_limited_total", Help: "Requests refused by a rate limit, by kind (view, unlock, host).",
		}, []string{"kind"}),
		unlocks: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_statuspage_unlock_attempts_total", Help: "Password attempts on protected pages, by result (ok, wrong).",
		}, []string{"result"}),
		errors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "proreta_statuspage_snapshot_errors_total", Help: "Snapshot lookups that failed (database or decoding).",
		}),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_statuspage_requests_total", Help: "Requests by mode (path: installation host, host: customer domain).",
		}, []string{"mode"}),
		hostLookups: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "proreta_statuspage_host_lookups_total", Help: "Customer host resolutions by result (hit: answered from the cache, miss: asked the database, unknown: malformed host, limited: refused by the unknown-host limiter).",
		}, []string{"result"}),
	}
	for _, r := range []string{"hit", "miss"} {
		m.cache.WithLabelValues(r)
	}
	for _, r := range []string{"path", "host"} {
		m.requests.WithLabelValues(r)
	}
	for _, r := range []string{"hit", "miss", "unknown", "limited"} {
		m.hostLookups.WithLabelValues(r)
	}
	for _, k := range []string{"view", "unlock", "host"} {
		m.limited.WithLabelValues(k)
	}
	for _, r := range []string{"ok", "wrong"} {
		m.unlocks.WithLabelValues(r)
	}
	if reg != nil {
		reg.MustRegister(m.cache, m.limited, m.unlocks, m.errors, m.requests, m.hostLookups)
	}
	return m
}

// NewHandler builds the public HTTP handler of cmd/statuspage.
func NewHandler(cfg Config, deps Deps) http.Handler {
	clk := deps.Clock
	if clk == nil {
		clk = clock.System{}
	}
	log := deps.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	members := deps.Members
	if members == nil {
		members, _ = deps.Source.(MemberSource)
	}
	h := &handler{cfg: cfg, cache: NewCache(deps.Source, clk), cookies: deps.Cookies, members: members, clock: clk, log: log,
		views:     NewLimiter(viewRate, viewBurst, maxLimiterKeys, clk),
		unlockIP:  NewLimiter(float64(unlockPerIP)/unlockWindow.Seconds(), unlockPerIP, maxLimiterKeys, clk),
		pageFails: NewLimiter(float64(failuresPerPage)/unlockWindow.Seconds(), failuresPerPage, maxLimiterKeys, clk),
		reserve:   NewLimiter(float64(reservePerVisitor)/unlockWindow.Seconds(), reservePerVisitor, maxLimiterKeys, clk),
		argon:     make(chan struct{}, 1),
		m:         newMetrics(deps.Registerer)}
	h.cache.OnLookup = func(hit bool) {
		if hit {
			h.m.cache.WithLabelValues("hit").Inc()
		} else {
			h.m.cache.WithLabelValues("miss").Inc()
		}
	}

	h.path = h.router(deps, func(r chi.Router) {
		r.Get("/status/_assets/status.css", h.serveCSS)
		r.Get("/status/{slug:[a-z0-9-]+}.json", h.serveJSON)
		r.Get("/status/{slug:[a-z0-9-]+}/feed.rss", h.serveRSS)
		r.Get("/status/{slug:[a-z0-9-]+}/badge", h.serveBadge)
		r.Get("/status/{slug:[a-z0-9-]+}/embed.js", h.serveEmbed)
		r.Post("/status/{slug:[a-z0-9-]+}/unlock", h.unlock)
		r.Get("/status/{slug:[a-z0-9-]+}", h.servePage)
	})
	if !cfg.CustomDomains {
		return h.countedAs("path", h.path)
	}

	hosts := deps.Hosts
	if hosts == nil {
		hosts, _ = deps.Source.(HostSource)
	}
	if hosts == nil {
		panic("public: custom domains need a HostSource")
	}
	h.hostsOf = NewHostClassifier(cfg.InstallationHosts)
	h.hosts = NewHostCache(hosts, clk)
	h.hostMisses = NewLimiter(hostMissRate, hostMissBurst, maxLimiterKeys, clk)
	h.unknownHosts = NewLimiter(unknownHostRate, unknownHostBurst, 1, clk)
	// Customer hosts: the host is the page, so no slug in the path. The stylesheet is static and
	// answers on every host without a lookup; every other route resolves the host first, and
	// anything else, /status/<slug> included, is the one 404.
	h.custom = h.router(deps, func(r chi.Router) {
		r.Get("/_assets/status.css", h.serveCSS)
		r.Group(func(r chi.Router) {
			r.Use(h.resolveHost)
			r.Get("/", h.servePage)
			r.Get("/status.json", h.serveJSON)
			r.Get("/feed.rss", h.serveRSS)
			r.Get("/badge", h.serveBadge)
			r.Get("/embed.js", h.serveEmbed)
			r.Get("/robots.txt", h.serveRobots)
			r.Post("/unlock", h.unlock)
		})
	})
	return h.countedAs("", http.HandlerFunc(h.dispatch))
}

// router builds one router with the shared middleware; routes registers the routes of a mode.
func (h *handler) router(deps Deps, routes func(chi.Router)) http.Handler {
	r := chi.NewRouter()
	r.Use(httpx.RequestID, httpx.AccessLog(h.log), httpx.Recover(h.log))
	if deps.HTTPMetrics != nil {
		r.Use(deps.HTTPMetrics.Middleware)
	}
	r.Use(middleware.GetHead, baseHeaders, httpx.MaxBody(maxPasswordForm), h.limitViews)
	routes(r)
	r.NotFound(h.notFound)
	r.MethodNotAllowed(h.notFound)
	return r
}

// countedAs counts each request by mode; an empty mode leaves that to next (the dispatcher).
func (h *handler) countedAs(mode string, next http.Handler) http.Handler {
	if mode == "" {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.m.requests.WithLabelValues(mode).Inc()
		next.ServeHTTP(w, r)
	})
}

// reqInfo says which host a request is for; it is set by dispatch for customer hosts only.
type reqInfo struct {
	custom bool
	host   string // normalised; "" for a malformed one
	slug   string // set by resolveHost
	https  bool   // the request arrived over TLS (for HSTS)
}

type infoKey struct{}

func infoOf(r *http.Request) reqInfo {
	ri, _ := r.Context().Value(infoKey{}).(reqInfo)
	return ri
}

// dispatch sends a request to the installation routes or the customer-host routes by its Host.
func (h *handler) dispatch(w http.ResponseWriter, r *http.Request) {
	kind, host := h.hostsOf.Classify(r.Host)
	if kind == HostInstallation {
		h.m.requests.WithLabelValues("path").Inc()
		h.path.ServeHTTP(w, r)
		return
	}
	h.m.requests.WithLabelValues("host").Inc()
	ri := reqInfo{custom: true, host: host, https: httpx.ForwardedHTTPS(r, h.cfg.TrustedProxyHops)}
	h.custom.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), infoKey{}, ri)))
}

// resolveHost maps the host to a slug (cached, with a limiter in front of every database lookup)
// A host that is not served gets the one 404.
func (h *handler) resolveHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ri := infoOf(r)
		if ri.host == "" {
			h.m.hostLookups.WithLabelValues("unknown").Inc()
			h.notFound(w, r)
			return
		}
		slug, found, ok := h.hosts.Cached(ri.host)
		if ok {
			h.m.hostLookups.WithLabelValues("hit").Inc()
		} else {
			// A client that asks for many hosts spends its own bucket first, so the shared one is
			// not emptied by one address; when either is empty the last answer (even an expired
			// one) is served, so a flood of random hosts cannot take a customer domain down.
			allowed, wait := h.hostMisses.Allow(h.clientKey(r))
			if allowed {
				allowed, wait = h.unknownHosts.Allow("lookup")
			}
			if !allowed {
				if slug, found, ok = h.hosts.Stale(ri.host); !ok {
					h.m.hostLookups.WithLabelValues("limited").Inc()
					h.m.limited.WithLabelValues("host").Inc()
					tooMany(w, wait)
					return
				}
				h.m.hostLookups.WithLabelValues("hit").Inc()
			}
			if allowed {
				var err error
				if slug, found, err = h.hosts.Fetch(r.Context(), ri.host); err != nil {
					h.log.ErrorContext(r.Context(), "status page host lookup failed", "error", err)
					h.unavailable(w)
					return
				}
				h.m.hostLookups.WithLabelValues("miss").Inc()
			}
		}
		if !found {
			h.notFound(w, r)
			return
		}
		ri.slug = slug
		if ri.https {
			w = &hstsWriter{ResponseWriter: w}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), infoKey{}, ri)))
	})
}

// baseHeaders apply to every answer, the 404 included.
func baseHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		hd.Set("Cross-Origin-Opener-Policy", "same-origin")
		hd.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), interest-cohort=()")
		hd.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		hd.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (h *handler) clientKey(r *http.Request) string {
	ip, ok := httpx.ForwardedClientIP(r, h.cfg.TrustedProxyHops)
	if !ok || !ip.IsValid() {
		// Without a usable X-Forwarded-For every such request shares one bucket.
		return "unknown"
	}
	return limitKey(ip)
}

// limitKey is an IPv4 address, or the /64 of an IPv6 address: one subscriber usually holds a
// whole /64, so per-address IPv6 limits would be free to dodge.
func limitKey(ip netip.Addr) string {
	ip = ip.Unmap()
	if ip.Is6() {
		p, _ := ip.Prefix(64)
		return p.String()
	}
	return ip.String()
}

func (h *handler) limitViews(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := h.views.Allow(h.clientKey(r)); !ok {
			h.m.limited.WithLabelValues("view").Inc()
			tooMany(w, wait)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func tooMany(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds()+0.999)))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write([]byte("Too many requests. Try again in a moment.\n"))
}

// lookup returns the entry of a well-formed slug; anything else is not found.
func (h *handler) lookup(r *http.Request) (string, Entry, bool, error) {
	slug := chi.URLParam(r, "slug")
	if ri := infoOf(r); ri.custom {
		slug = ri.slug
	}
	if !slugRe.MatchString(slug) {
		return slug, Entry{}, false, nil
	}
	e, err := h.cache.Lookup(r.Context(), slug)
	if err != nil {
		h.m.errors.Inc()
		h.log.ErrorContext(r.Context(), "status page lookup failed", "error", err)
		return slug, Entry{}, false, err
	}
	return slug, e, e.Found, nil
}

// lookupMiss answers a lookup that gave nothing: the 404 for a page that is not served, a 503 when
// the source failed, which must not be cached as "not found" while the database is down.
func (h *handler) lookupMiss(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		h.unavailable(w)
		return
	}
	h.notFound(w, r)
}

func (h *handler) unavailable(w http.ResponseWriter) {
	hd := w.Header()
	hd.Set("Content-Type", "text/plain; charset=utf-8")
	hd.Set("Cache-Control", "no-store")
	hd.Set("Retry-After", "5")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte("Temporarily unavailable. Try again in a moment.\n"))
}

// notFound is the one answer for unknown, unpublished, deleted and suspended pages, protected
// pages on their JSON, RSS, badge and embed routes, and every other path: same status, headers and
// body, so none of these cases can be told apart.
func (h *handler) notFound(w http.ResponseWriter, r *http.Request) {
	var buf bytes.Buffer
	_ = templates.ExecuteTemplate(&buf, "notfound", map[string]any{"CSSURL": cssURLFor(infoOf(r))})
	hd := w.Header()
	hd.Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "public, max-age=30")
	hd.Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write(buf.Bytes())
}

func cssURL() string { return "/status/_assets/status.css?v=" + cssVersion }

// cssURLFor is the stylesheet's URL on the host a request came to.
func cssURLFor(ri reqInfo) string {
	if ri.custom {
		return "/_assets/status.css?v=" + cssVersion
	}
	return cssURL()
}

// urls are the addresses of one page on the host a request came to. Paths are relative to the
// host; Origin is what absolute links (RSS, badge, embed) start with, never a configured constant on
// a customer host.
type urls struct {
	Origin                         string
	Page, JSON, RSS, Badge, Unlock string
}

func (h *handler) urlsOf(r *http.Request, slug string) urls {
	if ri := infoOf(r); ri.custom {
		return urls{Origin: "https://" + ri.host, Page: "/", JSON: "/status.json", RSS: "/feed.rss", Badge: "/badge", Unlock: "/unlock"}
	}
	base := "/status/" + slug
	return urls{Origin: h.cfg.PublicURL, Page: base, JSON: base + ".json", RSS: base + "/feed.rss", Badge: base + "/badge", Unlock: base + "/unlock"}
}

// PageURL is the absolute address of the page.
func (u urls) PageURL() string { return u.Origin + u.Page }

func (h *handler) serveRobots(w http.ResponseWriter, r *http.Request) {
	_, e, ok, err := h.lookup(r)
	if !ok {
		h.lookupMiss(w, r, err)
		return
	}
	body := "User-agent: *\nAllow: /\n"
	if e.PasswordHash != "" || e.MembersOnly {
		body = "User-agent: *\nDisallow: /\n"
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=30")
	_, _ = w.Write([]byte(body))
}

func (h *handler) serveCSS(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("ETag", `"`+cssVersion+`"`)
	if r.Header.Get("If-None-Match") == `"`+cssVersion+`"` {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write(stylesheet)
}

func newNonce() string {
	// Hex: valid in a CSP nonce and never changed by the template's attribute escaping.
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// pageHeaders is the policy of the HTML page: styles from this origin plus one nonce'd element,
// images only from the logo's origin, no scripts, no frames, forms only to this origin.
func pageHeaders(w http.ResponseWriter, nonce, imgSrc string, protected, custom bool) {
	hd := w.Header()
	img := "'none'"
	if imgSrc != "" {
		img = imgSrc
	}
	hd.Set("Content-Security-Policy", "default-src 'none'; style-src 'self' 'nonce-"+nonce+"'; img-src "+img+
		"; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	hd.Set("Content-Type", "text/html; charset=utf-8")
	if custom {
		hd.Set("Cross-Origin-Resource-Policy", "same-origin")
	}
	if protected {
		hd.Set("Cache-Control", "private, no-store")
		hd.Set("X-Robots-Tag", "noindex, nofollow")
	} else {
		hd.Set("Cache-Control", "public, max-age=30")
	}
}

func (h *handler) servePage(w http.ResponseWriter, r *http.Request) {
	slug, e, ok, err := h.lookup(r)
	if !ok {
		h.lookupMiss(w, r, err)
		return
	}
	if e.MembersOnly && !h.memberAllowed(w, r, slug) {
		return
	}
	protected := e.PasswordHash != "" || e.MembersOnly
	if e.PasswordHash != "" && !h.unlocked(r, slug, e) {
		h.renderLock(w, r, slug, e, "", http.StatusOK)
		return
	}
	nonce := newNonce()
	v := h.pageView(r, slug, e.Snapshot, nonce)
	v.NoIndex = protected
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, "page", v); err != nil {
		h.log.ErrorContext(r.Context(), "render status page", "error", err)
		h.notFound(w, r)
		return
	}
	pageHeaders(w, nonce, v.imgSrc, protected, v.Custom)
	if protected {
		w.Header().Set("Vary", "Cookie")
	}
	_, _ = w.Write(buf.Bytes())
}

// Names of the application's session cookie (internal/api). The renderer only reads it; it has no
// session of its own and asks the database through status_page_member_access.
const (
	sessionCookieSecure   = "__Host-proreta_session"
	sessionCookieInsecure = "proreta_session"
)

// memberAllowed lets a signed-in person of the page's project or organization through. Anyone else
// is answered here: a visitor without a session is sent to the sign-in and back, a person without
// access gets a 403. A custom host never serves such a page.
func (h *handler) memberAllowed(w http.ResponseWriter, r *http.Request, slug string) bool {
	if infoOf(r).custom || h.members == nil {
		h.notFound(w, r)
		return false
	}
	name := sessionCookieInsecure
	if h.cfg.CookieSecure {
		name = sessionCookieSecure
	}
	access := AccessLogin
	if c, err := r.Cookie(name); err == nil && c.Value != "" {
		sum := sha256.Sum256([]byte(c.Value))
		access, err = h.members.MemberAccess(r.Context(), slug, sum[:])
		if err != nil {
			h.m.errors.Inc()
			h.log.ErrorContext(r.Context(), "status page member access failed", "error", err)
			h.unavailable(w)
			return false
		}
	}
	if access == AccessOK {
		return true
	}
	hd := w.Header()
	hd.Set("Cache-Control", "private, no-store")
	hd.Set("Vary", "Cookie")
	hd.Set("X-Robots-Tag", "noindex, nofollow")
	if access == AccessForbidden {
		hd.Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("You do not have access to this status page.\n"))
		return false
	}
	http.Redirect(w, r, "/login?next="+url.QueryEscape("/status/"+slug), http.StatusFound)
	return false
}

func (h *handler) unlocked(r *http.Request, slug string, e Entry) bool {
	if ri := infoOf(r); ri.custom {
		c, err := r.Cookie(HostCookieName)
		return err == nil && h.cookies != nil && h.cookies.HostValid(c.Value, ri.host, slug, e.PasswordHash, h.clock.Now())
	}
	c, err := r.Cookie(CookieName)
	return err == nil && h.cookies != nil && h.cookies.Valid(c.Value, slug, e.PasswordHash, h.clock.Now())
}

func (h *handler) renderLock(w http.ResponseWriter, r *http.Request, slug string, e Entry, msg string, status int) {
	nonce := newNonce()
	v := h.pageView(r, slug, e.Snapshot, nonce)
	v.NoIndex, v.Error, v.Canonical = true, msg, ""
	// Anyone with the address sees the lock page, so it names nothing the maintainers chose.
	v.Title = "Protected status page"
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, "lock", v); err != nil {
		h.log.ErrorContext(r.Context(), "render lock page", "error", err)
		h.notFound(w, r)
		return
	}
	pageHeaders(w, nonce, "", true, v.Custom)
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// unlock checks a password (argon2id, one at a time, limited per IP and per page) and sets the
// signed cookie scoped to the page's path.
func (h *handler) unlock(w http.ResponseWriter, r *http.Request) {
	slug, e, ok, err := h.lookup(r)
	if !ok || e.PasswordHash == "" {
		h.lookupMiss(w, r, err)
		return
	}
	if !h.sameOrigin(r) {
		h.notFound(w, r)
		return
	}
	client := h.clientKey(r)
	reserveKey := slug + "\x00" + client
	if ok, wait := h.unlockIP.Allow(client); !ok {
		h.m.limited.WithLabelValues("unlock").Inc()
		tooMany(w, wait)
		return
	}
	if ok, _ := h.pageFails.Has(slug); !ok {
		if ok, wait := h.reserve.Has(reserveKey); !ok {
			h.m.limited.WithLabelValues("unlock").Inc()
			tooMany(w, wait)
			return
		}
	}
	if err := r.ParseForm(); err != nil {
		h.renderLock(w, r, slug, e, "The password could not be read. Try again.", http.StatusBadRequest)
		return
	}
	password := r.PostForm.Get("password")
	if password == "" || len(password) > statuspages.MaxPasswordBytes || !h.verify(r.Context(), password, e.PasswordHash) {
		h.m.unlocks.WithLabelValues("wrong").Inc()
		h.pageFails.Take(slug)
		h.reserve.Take(reserveKey)
		h.renderLock(w, r, slug, e, "That password is not correct.", http.StatusUnauthorized)
		return
	}
	h.m.unlocks.WithLabelValues("ok").Inc()
	// Secure comes from PRORETA_COOKIE_SECURE (default true); gosec G124 only accepts a literal true.
	// Lax, not Strict: a visitor who unlocked the page and later follows a link to it from a mail or
	// chat (a cross-site navigation) stays unlocked; the cookie only reads a page, so Lax is enough.
	c := &http.Cookie{ //nolint:gosec // G124: HttpOnly and SameSite=Lax are literal, Secure is configurable (default true)
		Name: CookieName, Value: h.cookies.Value(slug, e.PasswordHash, h.clock.Now()), Path: "/status/" + slug,
		MaxAge: int(CookieTTL.Seconds()), HttpOnly: true, Secure: h.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	}
	if ri := infoOf(r); ri.custom {
		// __Host-: Secure, Path=/ and no Domain, so the cookie belongs to this exact host; the host is
		// also in the MAC. A customer host is always served over HTTPS.
		c = &http.Cookie{ //nolint:gosec // G124: HttpOnly, Secure and SameSite=Lax are literal
			Name: HostCookieName, Value: h.cookies.HostValue(ri.host, slug, e.PasswordHash, h.clock.Now()), Path: "/",
			MaxAge: int(CookieTTL.Seconds()), HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
		}
	}
	http.SetCookie(w, c)
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, h.urlsOf(r, slug).Page, http.StatusSeeOther) //nolint:gosec // a path built from the slug pattern or "/"
}

// sameOrigin refuses a cross-site form post (login CSRF) when the browser tells the origin.
func (h *handler) sameOrigin(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	switch o := r.Header.Get("Origin"); o {
	case "":
		return true
	case "null":
		return r.Header.Get("Sec-Fetch-Site") == "same-origin"
	default:
		if ri := infoOf(r); ri.custom {
			return o == "https://"+ri.host
		}
		return h.cfg.PublicURL != "" && o == h.cfg.PublicURL
	}
}

func (h *handler) verify(ctx context.Context, password, hash string) bool {
	select {
	case h.argon <- struct{}{}:
	case <-ctx.Done():
		return false
	}
	defer func() { <-h.argon }()
	ok, err := crypto.VerifyPassword(password, hash)
	return err == nil && ok
}

// publicOnly serves a JSON, RSS, badge or embed answer only for a page without a password.
func (h *handler) publicOnly(w http.ResponseWriter, r *http.Request) (string, Entry, bool) {
	slug, e, ok, err := h.lookup(r)
	if !ok || e.PasswordHash != "" || e.MembersOnly {
		h.lookupMiss(w, r, err)
		return "", Entry{}, false
	}
	return slug, e, true
}

// cached sets the shared-cache headers and answers 304 to a matching If-None-Match.
func cached(w http.ResponseWriter, r *http.Request, etag string) bool {
	tag := `"` + etag + `"`
	w.Header().Set("ETag", tag)
	w.Header().Set("Cache-Control", "public, max-age=30")
	for _, v := range strings.Split(r.Header.Get("If-None-Match"), ",") {
		if strings.TrimSpace(v) == tag || strings.TrimSpace(v) == "W/"+tag {
			w.WriteHeader(http.StatusNotModified)
			return true
		}
	}
	return false
}

func (h *handler) serveJSON(w http.ResponseWriter, r *http.Request) {
	_, e, ok := h.publicOnly(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if cached(w, r, e.ETag) {
		return
	}
	_, _ = w.Write(e.JSON)
}

func (h *handler) serveEmbed(w http.ResponseWriter, r *http.Request) {
	slug, e, ok := h.publicOnly(w, r)
	if !ok {
		return
	}
	u := h.urlsOf(r, slug)
	src, _ := json.Marshal(u.Origin + u.Badge)
	title, _ := json.Marshal("Status of " + e.Snapshot.Page.Title)
	js := "(function(){var s=document.currentScript;if(!s||!s.parentNode)return;" +
		"var f=document.createElement(\"iframe\");f.src=" + string(src) + ";f.title=" + string(title) + ";" +
		"f.width=\"260\";f.height=\"40\";f.loading=\"lazy\";f.referrerPolicy=\"no-referrer\";" +
		"f.setAttribute(\"scrolling\",\"no\");f.style.border=\"0\";f.style.colorScheme=\"normal\";" +
		"s.parentNode.insertBefore(f,s.nextSibling);})();\n"
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cross-Origin-Resource-Policy", "cross-origin")
	if cached(w, r, e.ETag) {
		return
	}
	_, _ = w.Write([]byte(js))
}

// badgeCSS is the whole style of the badge, sent in its nonce'd element.
const badgeCSS = `:root{color-scheme:light dark}html,body{margin:0;background:transparent}` +
	`a{display:inline-flex;align-items:center;gap:8px;height:30px;padding:0 12px;border:1px solid light-dark(oklch(0.82 0.005 250),oklch(0.32 0.006 250));` +
	`background:light-dark(oklch(0.985 0.002 250),oklch(0.165 0.005 250));color:light-dark(oklch(0.21 0.008 250),oklch(0.93 0.004 250));` +
	`font:500 13px/1 system-ui,-apple-system,"Segoe UI",sans-serif;text-decoration:none;white-space:nowrap}` +
	`a:hover{text-decoration:underline}.shape{display:inline-block;width:9px;height:9px}` +
	`.s-operational{border-radius:50%;background:light-dark(oklch(0.62 0.13 155),oklch(0.7 0.13 155))}` +
	`.s-degraded{background:light-dark(oklch(0.75 0.14 75),oklch(0.8 0.13 75));transform:rotate(45deg) scale(.85)}` +
	`.s-partial_outage,.s-major_outage{background:light-dark(oklch(0.53 0.2 27),oklch(0.72 0.16 27));clip-path:polygon(50% 0,100% 100%,0 100%)}` +
	`.s-no_data{border-radius:50%;border:1.5px solid light-dark(oklch(0.5 0.008 250),oklch(0.66 0.006 250));box-sizing:border-box}`

func (h *handler) serveBadge(w http.ResponseWriter, r *http.Request) {
	slug, e, ok := h.publicOnly(w, r)
	if !ok {
		return
	}
	nonce := newNonce()
	badgeStyle := template.CSS(badgeCSS) //nolint:gosec // badgeCSS is a constant
	var buf bytes.Buffer
	if err := templates.ExecuteTemplate(&buf, "badge", map[string]any{
		"Nonce": nonce, "BadgeCSS": badgeStyle, "Status": e.Snapshot.Status, "StatusText": overallText(e.Snapshot.Status),
		"PageURL": h.urlsOf(r, slug).PageURL(),
	}); err != nil {
		h.notFound(w, r)
		return
	}
	hd := w.Header()
	// The badge is made to be framed by any site; it still runs no script.
	hd.Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+nonce+"'; frame-ancestors *; base-uri 'none'; form-action 'none'")
	hd.Del("X-Frame-Options")
	hd.Set("Cross-Origin-Resource-Policy", "cross-origin")
	hd.Set("Content-Type", "text/html; charset=utf-8")
	hd.Set("Cache-Control", "public, max-age=30")
	hd.Set("X-Robots-Tag", "noindex, nofollow")
	_, _ = w.Write(buf.Bytes())
}

// plainText neutralises the HTML characters of text people wrote: feed readers render an item's
// description as HTML once the XML is decoded, so XML escaping alone would let markup through.
func plainText(s string) string { return template.HTMLEscapeString(s) }

type rss struct {
	XMLName xml.Name   `xml:"rss"`
	Version string     `xml:"version,attr"`
	Channel rssChannel `xml:"channel"`
}

type rssChannel struct {
	Title       string    `xml:"title"`
	Link        string    `xml:"link"`
	Description string    `xml:"description"`
	Language    string    `xml:"language"`
	LastBuild   string    `xml:"lastBuildDate"`
	TTL         int       `xml:"ttl"`
	Items       []rssItem `xml:"item"`
}

type rssItem struct {
	Title       string  `xml:"title"`
	Link        string  `xml:"link"`
	Description string  `xml:"description"`
	PubDate     string  `xml:"pubDate"`
	GUID        rssGUID `xml:"guid"`
}

type rssGUID struct {
	IsPermaLink bool   `xml:"isPermaLink,attr"`
	Value       string `xml:",chardata"`
}

func (h *handler) serveRSS(w http.ResponseWriter, r *http.Request) {
	slug, e, ok := h.publicOnly(w, r)
	if !ok {
		return
	}
	s := e.Snapshot
	link := h.urlsOf(r, slug).PageURL()
	feed := rss{Version: "2.0", Channel: rssChannel{Title: s.Page.Title + " incidents", Link: link,
		Description: "Incidents of " + s.Page.Title + " (opened and resolved).", Language: "en",
		LastBuild: s.GeneratedAt.UTC().Format(time.RFC1123Z), TTL: 1}}
	add := func(inc statuspages.Incident) {
		feed.Channel.Items = append(feed.Channel.Items, rssItem{
			Title: inc.Title, Link: link + "#incident-" + inc.ID, PubDate: inc.StartedAt.UTC().Format(time.RFC1123Z),
			Description: "Started " + formatTime(inc.StartedAt) + ".", GUID: rssGUID{Value: inc.ID + "-opened"},
		})
		// Public updates of a published incident, as plain text (see plainText).
		for _, u := range inc.Updates {
			title := "Update: " + inc.Title
			if u.Status != "" {
				title = statusWord(u.Status) + ": " + inc.Title
			}
			feed.Channel.Items = append(feed.Channel.Items, rssItem{
				Title: title, Link: link + "#incident-" + inc.ID, PubDate: u.At.UTC().Format(time.RFC1123Z),
				Description: plainText(u.Body), GUID: rssGUID{Value: inc.ID + "-update-" + strconv.FormatInt(u.At.Unix(), 10)},
			})
		}
		if inc.ResolvedAt != nil {
			feed.Channel.Items = append(feed.Channel.Items, rssItem{
				Title: "Resolved: " + inc.Title, Link: link + "#incident-" + inc.ID, PubDate: inc.ResolvedAt.UTC().Format(time.RFC1123Z),
				Description: "Resolved " + formatTime(*inc.ResolvedAt) + " after " + formatDuration(inc.DurationSeconds) + ".",
				GUID:        rssGUID{Value: inc.ID + "-resolved"},
			})
		}
		if inc.Postmortem != nil && inc.ResolvedAt != nil {
			feed.Channel.Items = append(feed.Channel.Items, rssItem{
				Title: "Postmortem: " + inc.Title, Link: link + "#incident-" + inc.ID, PubDate: inc.ResolvedAt.UTC().Format(time.RFC1123Z),
				Description: plainText(*inc.Postmortem), GUID: rssGUID{Value: inc.ID + "-postmortem"},
			})
		}
	}
	for _, inc := range s.ActiveIncidents {
		add(inc)
	}
	for _, inc := range s.PastIncidents {
		add(inc)
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	if cached(w, r, e.ETag) {
		return
	}
	_, _ = w.Write([]byte(xml.Header))
	enc := xml.NewEncoder(w)
	_ = enc.Encode(feed)
}

// view types of the HTML templates.
type pageView struct {
	Nonce, Title, Description, LogoURL  string
	AccentCSS                           template.CSS
	CSSURL, RSSURL, JSONURL, UnlockURL  string
	Canonical, AbuseURL                 string
	Custom, HasNoData                   bool
	Status                              statuspages.Status
	StatusText, Generated, GeneratedISO string
	Groups                              []groupView
	Active, Past                        []incidentView
	NoIndex                             bool
	Error                               string
	imgSrc                              string
}

type groupView struct {
	Name       string
	Components []componentView
}

type componentView struct {
	Name, StatusText, Uptime, Summary string
	Status                            statuspages.Status
	Bars                              []barView
}

// barView is one day of a component's bar: its tip shows the date, what the day holds (one line
// per incident, or "No incidents") and the uptime.
type barView struct {
	Status statuspages.Status
	Date   string
	Rows   []string
}

type incidentView struct {
	Ref, Title, Start, StartISO, End, EndISO, Duration string
	// StatusText is the status of a published incident ("" for an automatic one).
	StatusText string
	Updates    []updateView
	// Postmortem is Markdown source, shown as escaped text with its line breaks.
	Postmortem string
}

type updateView struct {
	At, AtISO, StatusText, Body string
}

// published fills the parts of a view only published incidents have.
func published(iv incidentView, inc statuspages.Incident) incidentView {
	if inc.Status != "open" && inc.Status != "resolved" || len(inc.Updates) > 0 {
		iv.StatusText = statusWord(inc.Status)
	}
	for _, u := range inc.Updates {
		uv := updateView{At: formatTime(u.At), AtISO: u.At.UTC().Format(time.RFC3339), Body: u.Body}
		if u.Status != "" {
			uv.StatusText = statusWord(u.Status)
		}
		iv.Updates = append(iv.Updates, uv)
	}
	if inc.Postmortem != nil {
		iv.Postmortem = *inc.Postmortem
	}
	return iv
}

// statusWord is the public word of an incident status.
func statusWord(s string) string {
	switch s {
	case "investigating":
		return "Investigating"
	case "identified":
		return "Identified"
	case "mitigated":
		return "Mitigated"
	case "resolved":
		return "Resolved"
	}
	return "Update"
}

func (h *handler) pageView(r *http.Request, slug string, s statuspages.Snapshot, nonce string) pageView {
	u := h.urlsOf(r, slug)
	ri := infoOf(r)
	v := pageView{Nonce: nonce, Title: s.Page.Title, Description: s.Page.Description, CSSURL: cssURLFor(ri),
		RSSURL: u.RSS, JSONURL: u.JSON, UnlockURL: u.Unlock,
		Status: s.Status, StatusText: overallText(s.Status), Generated: formatTime(s.GeneratedAt), GeneratedISO: s.GeneratedAt.UTC().Format(time.RFC3339)}
	if v.Title == "" {
		v.Title = "Status"
	}
	if ri.custom {
		v.Custom, v.AbuseURL, v.Canonical = true, h.cfg.AbuseURL, u.PageURL()
	}
	// The accent goes through a strict pattern again before it reaches the style element.
	if s.Page.AccentColor != nil && statuspages.ValidAccent(*s.Page.AccentColor) {
		v.AccentCSS = template.CSS(":root{--accent:" + *s.Page.AccentColor + "}") //nolint:gosec // G203: #rrggbb checked by ValidAccent
	}
	if s.Page.LogoURL != nil {
		if origin, ok := statuspages.LogoOrigin(*s.Page.LogoURL); ok {
			v.LogoURL, v.imgSrc = *s.Page.LogoURL, origin
		}
	}
	var cur *groupView
	for _, c := range s.Components {
		name := ""
		if c.Group != nil {
			name = *c.Group
		}
		if cur == nil || cur.Name != name {
			v.Groups = append(v.Groups, groupView{Name: name})
			cur = &v.Groups[len(v.Groups)-1]
		}
		cv := componentView{Name: c.Name, Status: c.Status, StatusText: componentText(c.Status), Uptime: "No data"}
		if c.Uptime != nil {
			cv.Uptime = formatPercent(*c.Uptime) + " uptime"
		}
		cv.Summary = "Last 90 days: " + cv.Uptime + "."
		for _, d := range c.Days {
			bar := barView{Status: d.Status, Date: formatDay(d.Date), Rows: d.Notes}
			if len(bar.Rows) == 0 {
				switch d.Status {
				case statuspages.Operational:
					bar.Rows = []string{"No incidents"}
				case statuspages.NoData:
					bar.Rows = []string{"No data"}
				default:
					bar.Rows = []string{componentText(d.Status)}
				}
			}
			cv.Bars = append(cv.Bars, bar)
			if d.Status == statuspages.NoData {
				v.HasNoData = true
			}
		}
		cur.Components = append(cur.Components, cv)
	}
	for _, inc := range s.ActiveIncidents {
		v.Active = append(v.Active, published(incidentView{Ref: inc.ID, Title: inc.Title, Start: formatTime(inc.StartedAt),
			StartISO: inc.StartedAt.UTC().Format(time.RFC3339), Duration: formatDuration(inc.DurationSeconds)}, inc))
	}
	for _, inc := range s.PastIncidents {
		iv := incidentView{Ref: inc.ID, Title: inc.Title, Start: formatTime(inc.StartedAt),
			StartISO: inc.StartedAt.UTC().Format(time.RFC3339), Duration: formatDuration(inc.DurationSeconds)}
		if inc.ResolvedAt != nil {
			iv.End, iv.EndISO = formatTime(*inc.ResolvedAt), inc.ResolvedAt.UTC().Format(time.RFC3339)
		}
		v.Past = append(v.Past, published(iv, inc))
	}
	return v
}

func overallText(s statuspages.Status) string {
	switch s {
	case statuspages.Operational:
		return "All systems operational"
	case statuspages.Degraded:
		return "Degraded performance"
	case statuspages.PartialOutage:
		return "Partial outage"
	case statuspages.MajorOutage:
		return "Major outage"
	}
	return "No status data yet"
}

func componentText(s statuspages.Status) string {
	switch s {
	case statuspages.Operational:
		return "Operational"
	case statuspages.Degraded:
		return "Degraded"
	case statuspages.Outage:
		return "Outage"
	}
	return "No data"
}

func formatTime(t time.Time) string { return t.UTC().Format("2 Jan 2006, 15:04") + " UTC" }

// formatDay is the date of a bar's tip: "Thu, Dec 10, 2026".
func formatDay(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("Mon, Jan 2, 2006")
}

func formatDate(d string) string {
	t, err := time.Parse(time.DateOnly, d)
	if err != nil {
		return d
	}
	return t.Format("2 Jan 2006")
}

func formatPercent(p float64) string {
	s := strconv.FormatFloat(p, 'f', 2, 64)
	if p >= 99.995 && p < 100 {
		s = "99.99"
	}
	return s + " %"
}

func formatDuration(secs int64) string {
	d := time.Duration(secs) * time.Second
	switch {
	case d < time.Minute:
		return "less than a minute"
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + " min"
	case d < 48*time.Hour:
		h, m := int(d.Hours()), int(d.Minutes())%60
		if m == 0 {
			return strconv.Itoa(h) + " h"
		}
		return strconv.Itoa(h) + " h " + strconv.Itoa(m) + " min"
	}
	return strconv.Itoa(int(d.Hours()/24)) + " days"
}
