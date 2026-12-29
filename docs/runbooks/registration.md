# Runbook: open registration

Registration is closed by default. This page is for an operator who opens it (`config.registrationEnabled: true`, or **Admin → Registration**), so that anyone can create an organization. It covers the limit per client address and the optional check with Cloudflare Turnstile.

Both apply to a registration by password **without an invitation**. A person with an invitation link has no Turnstile check and does not use the registration limit. A sign-up with Google or GitHub has neither of the two: the provider makes sure that the person has an account there.

## The limit per client address
One client address can send 5 registrations in one hour. After that, the api answers 429 with `Retry-After`. You cannot change the number.

- A success, a taken address, a refused Turnstile token and a token that the api cannot check now count. A form with an error (a short password, an invalid address) does not count, and a registration without a token does not count.
- The limit for sign-in attempts (30 in 15 minutes) stays as it was. It also counts registrations.
- Each api replica counts by itself, in memory. With 2 replicas, one address can send up to 10 registrations in one hour. A restart clears the count.
- An IPv6 client counts as its /64 network. Persons behind one shared IPv4 address (an office, a mobile network) share the 5 registrations. Send invitations to colleagues instead.

**`config.trustedProxyHops` must be correct.** When it is too low, the api sees the address of your proxy for every client, so the whole world shares 5 registrations in one hour. When it is too high, a client can write any address into `X-Forwarded-For` and avoid the limit.

## Cloudflare Turnstile
Turnstile is a check that a visitor is a person. It is off by default. When it is on, the registration page shows the Turnstile widget, and the api asks Cloudflare if the token of the widget is valid. The api does this before it calculates the password hash and before it writes to the database.

### 1. Create the widget
In the Cloudflare dashboard, open **Turnstile** and add a widget. Add the host of `config.publicUrl` (for example `proreta.example.com`) as the hostname. You get a site key, which is public, and a secret key.

### 2. Give the keys to the api
```sh
kubectl -n proreta create secret generic proreta-turnstile --from-literal=secret_key='<secret key>'
```

```yaml
config:
  turnstileSiteKey: "<site key>"
secrets:
  turnstile:
    existingSecret: proreta-turnstile
```

With External Secrets, leave `existingSecret` empty and put a JSON secret with the property `secret_key` at `secrets.turnstile.remoteKey`. Without the chart, set `PRORETA_TURNSTILE_SITE_KEY` and `PRORETA_TURNSTILE_SECRET_KEY` for the api. The api does not start with only one of them. The [Docker Compose setup](../install-docker.md) does not support Turnstile.

The api must reach `challenges.cloudflare.com` on port 443. It uses no HTTP proxy.

### 3. Allow Cloudflare in the Content-Security-Policy
The web image sends a policy that allows scripts from its own host only, so the browser blocks the widget. The image does not change this policy. Your proxy or Gateway must **replace** the header for the web app. Add `https://challenges.cloudflare.com` to `script-src`, and add the directive `frame-src https://challenges.cloudflare.com`. No other directive changes. The full header is:

```
Content-Security-Policy: default-src 'none'; script-src 'self' https://challenges.cloudflare.com; frame-src https://challenges.cloudflare.com; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; manifest-src 'self'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'
```

Do not add a second header next to the one of the image: a browser applies both, and the stricter one still blocks the widget. With a Gateway API HTTPRoute, a `ResponseHeaderModifier` filter with `set` replaces the header. The HTTPRoute of the chart has no such filter, so use your own route (`httpRoute.enabled: false`) or a policy of your Gateway. Compare the header with `web/security-headers.conf` when you upgrade.

### 4. Check it
1. `curl -s https://proreta.example.com/api/v1/public/config` shows `turnstileSiteKey`.
2. `curl -sI https://proreta.example.com/register` shows exactly one `Content-Security-Policy` header, with the Cloudflare origin.
3. Open `/register` in a private window. The widget is above the **Create account** button. Create an account.

### What Cloudflare gets
- The browser of a visitor of `/register` loads a script and a frame from `challenges.cloudflare.com`. Cloudflare sees the address and the browser data of that visitor. The page does not load the script when Turnstile is off or when the person has an invitation link. Name this in your privacy notice.
- The api sends the secret key and the token to `https://challenges.cloudflare.com/turnstile/v0/siteverify`. It does not send the address of the client, the email address or anything else.

The api also compares the hostname in the answer with the host of `config.publicUrl`, and refuses a token from another host.

### When Cloudflare does not answer
The api refuses the registration with 503 (`urn:proreta:problem:challenge-unavailable`). It waits 5 seconds at most. The attempt counts for the limit of 5 registrations, so a person who tries again and again can get 429 for up to one hour. It does not count for the limit of sign-in attempts. Sign-in, invitations and sign-up with a provider work as before. To open registration without the check, remove `config.turnstileSiteKey`.

## Troubleshooting
| What you see | Cause and what to do |
|---|---|
| The page says "The human check did not load." | The Content-Security-Policy still blocks Cloudflare (look at the browser console), the hostname is not in the widget settings, or the visitor uses a content blocker. |
| 403 `challenge-failed` for everybody, and the api log says `solved on another host` | The page has another host than `config.publicUrl`. The log line has both hosts. |
| 503 `challenge-unavailable`, and the api log has `invalid-input-secret` | The secret key is wrong or belongs to another widget. |
| 503 `challenge-unavailable`, and the api log has a timeout or a connection error | The api cannot reach `challenges.cloudflare.com`. Check the egress rules, the DNS and `config.blockedCIDRs`. |
| 429 for everybody | `config.trustedProxyHops` is too low, see above. |

The test keys of Cloudflare answer with the hostname `example.com`. The api refuses their tokens unless `config.publicUrl` has that host.

The metric `proreta_auth_registrations_total` counts the results `rate_limited`, `challenge_failed` and `challenge_unavailable` ([Observability](observability.md#api)).
