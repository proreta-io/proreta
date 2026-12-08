# web

React SPA for Proreta: Vite, React, TypeScript (strict), React Router, TanStack Query, Tailwind v4 with our own design system in `src/components/ui/`. The API client is generated from `../api/openapi.yaml`.

Requires Node 22 (`.nvmrc`).

## Commands

```bash
npm ci               # install from the lockfile
npm run dev          # dev server on :5173, /api proxied to PRORETA_API_TARGET (default http://localhost:8080), /status to PRORETA_STATUSPAGE_TARGET (default http://localhost:8081), port from PRORETA_WEB_PORT
npm run dev:mock     # dev server with a fake API in memory (mock/api.ts): no backend, awkward test data
npm run build        # typecheck + production build into dist/
npm run preview      # serve dist/ locally
npm run lint         # eslint (flat config, type-aware rules on src/)
npm run knip         # unused files, exports and dependencies
npm run typecheck    # tsc --noEmit
npm test             # vitest (jsdom + Testing Library), fetch is mocked, no network
npm run format       # prettier --write
npm run format:check # prettier --check (CI)
npm run gen:api      # regenerate src/api/generated from ../api/openapi.yaml
```

## Pointing the dev server at an API

`npm run dev` proxies `/api` to `PRORETA_API_TARGET`, so the browser sees one origin and the session cookie works as in production.

```bash
# a backend running locally (cmd/api on :8080)
npm run dev

# a deployed API, e.g. through a port-forward or an internal hostname you can reach
PRORETA_API_TARGET=https://proreta.example.com npm run dev
```

The session cookie is `Secure`. Against a remote HTTPS target the proxy rewrites the `Host` (`changeOrigin`), but the browser talks to `http://localhost:5173`; browsers accept `Secure` cookies on `localhost`, so this works in Chrome and Firefox. If login succeeds but the next request is 401, the cookie was dropped: use a local API instead.

## API client

`npm run gen:api` runs `openapi-typescript` on `../api/openapi.yaml` and writes `src/api/generated/schema.ts` (formatted with Prettier). The generated file is committed; CI regenerates it and fails when it differs, so run the command after every spec change and commit the result. The npm `overrides` entry lets `openapi-typescript` (peer `typescript@^5`) use the project's TypeScript 6.

`src/api/client.ts` wraps it with `openapi-fetch`:

- `apiFetch` adds `X-CSRF-Token` to POST, PUT, PATCH and DELETE and keeps cookies same-origin. The token comes from login or `GET /auth/me` and is kept in memory only (never in `localStorage` or `sessionStorage`); a reload fetches it again.
- Any 401 (except a failed login) calls the handler registered by `AuthProvider`, which drops the session and cached data; the route guard then redirects to `/login` and returns to the original path after sign-in.
- `unwrap` resolves to the response data or throws `ApiError` built from the problem+json body (`status`, `title`, `detail`, `requestId`, `fieldErrors`). An unreachable server is status 0. `errorMessage` turns any error into short UI copy: unreachable server, refused CSRF token, 5xx, a plan limit, else the server's `detail` or `title`.
- `src/api/endpoints.ts` has one function per operation and the TanStack Query keys.

## Layout

- `src/main.tsx` providers (error boundary, Query, Router, auth, toasts); `src/App.tsx` routes
- `src/auth/` session context (`GET /auth/me`), login, registration and logout, `RequireAuth` route guard
- `src/api/` the client, one function per operation, the generated schema
- `src/components/ui/` the design system: tokens (`theme.css`), components
- `src/components/` app shell (top bar, user menu, organization and project switchers), toasts, error boundary, loading and error states, shared panels and forms
- `src/pages/` one file per screen (sign-in, registration, password reset, monitors, status pages and their domains, Specula, members and invitations, projects, settings, profile); `src/pages/admin/` the platform admin panel. `/register` is linked only when `GET /api/v1/public/config` says `registrationEnabled`
- `src/lib/` pure helpers with unit tests: formatting (`format.ts`: all durations, times and numbers, local time zone), form validation that mirrors the server (`monitorForm.ts`, `registerForm.ts`, `passwordForm.ts`), roles and permissions, plan limits, the Signal Ribbon geometry (`ribbon.ts`) and similar
- `src/test/utils.tsx` test helpers: `mockApi` routes `fetch` by `METHOD /path` and answers 501 for any route a test did not declare, so a test fails visibly on an unexpected call

Data refreshes every 15 s (`POLL_MS`); TanStack Query pauses polling while the tab is hidden. Every page shows its own error state when a request fails, so one failing endpoint does not break the rest of the page.

## Production image

`Dockerfile` builds the SPA and serves `dist/` with `nginxinc/nginx-unprivileged` on port 8080 as a non-root user; the root filesystem can be read-only. `nginx.conf` provides:

- SPA fallback (`try_files $uri /index.html`); `/healthz` answers 200 from nginx itself
- `Cache-Control: immutable` (1 year) for hashed files in `/assets/`, `no-cache` for `index.html`
- security headers: `nosniff`, `Referrer-Policy: no-referrer`, `X-Frame-Options: DENY`, `Permissions-Policy` (camera, microphone, geolocation off), `Cross-Origin-Opener-Policy: same-origin`, and a CSP limited to same origin; scripts are `'self'` only
- all nginx temp paths in `/tmp`, so only `/tmp` must be writable

CSP note: no inline scripts and no inline styles (`style-src 'self'`). The few computed values (ribbon heights, meter widths) are set by React through the CSSOM, which CSP does not restrict; never add a `<style>` tag or an HTML `style` attribute outside React. The API is same-origin, so `connect-src 'self'` is enough; pointing the production build at another origin would need both CSP and CORS changes.

```bash
docker build -t proreta-web web
docker run --rm --read-only --tmpfs /tmp -p 8080:8080 proreta-web
```
