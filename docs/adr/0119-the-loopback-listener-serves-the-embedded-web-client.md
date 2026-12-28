# ADR-0119: The loopback listener serves the embedded web client

- **Status:** Accepted
- **Date:** 2026-12-05
- **Amends:** [ADR-0110](0110-an-opt-in-loopback-listener-carries-the-local-api-for-browsers.md)
- **Amended by:** [ADR-0137](0137-the-web-client-is-an-admin-client-on-mantine.md) — `style-src` of the page carries a nonce per response; the build lists its licences; CI opens the page in a real browser

## Context

ADR-0110 gave browsers `coagent.v1` on an opt-in loopback listener and left a same-origin page to a future Web UI
stage: the daemon served no files, and every browser caller had to be listed in `api.origins`. The web client in
`web/` then ran only from the Vite dev server, which proxies `/coagent.v1.*` to the daemon and strips `Origin`.
Running a coagent therefore meant running node next to it. The operator wants the daemon itself to serve the
client, while every Go gate, `make build` and CI `Verify` keep building without node, and the listener keeps the
single authentication model ADR-0110 chose.

The client holds an operator token in browser storage. Anything that runs script in its origin can take that token
and act as the operator, `/config` included, so the page must not run script or load content it did not ship.

## Decision

The binary embeds the client's production build and the loopback listener serves it.

- **Package.** `internal/webui` embeds `all:dist`. Vite writes the build to `internal/webui/dist/client`, which git
  ignores; the committed `dist/.gitkeep` keeps the embed valid without a build. When `index.html` is missing, every
  static request gets `404 text/plain` with `coagent was built without its web client. Build it with "make web
  build", then reinstall.`
- **Routing.** `localapi` does not import `webui`; the composition root passes its handler to `AttachLoopback`.
  Inside the unchanged browser guard, after its host and origin checks, `GET` and `HEAD` whose path does not start
  with `/coagent.v1.` go to the web client without a token. Every other request reaches the unchanged token check
  and Connect handler. No `coagent.v1` method is a Connect `GET`, so a read under `/coagent.v1.` still meets the
  token check. DNS rebinding cannot read the page: the host check runs first.
- **Own origin.** The listener always allows its own origins, `http://<bound address>` and
  `http://localhost:<port>`. `api.origins` lists only other callers. A module script, a stylesheet with
  `crossorigin` and a font all send `Origin`, so the page's own assets need this as much as its API calls.
- **Headers.** Every static response (files, 404s, the notice) carries
  `Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self';
  connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`,
  `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. Files under `assets/` are named by content
  hash and get `Cache-Control: public, max-age=31536000, immutable`; everything else gets `no-cache`. The policy has
  no `upgrade-insecure-requests`, since the listener is plain HTTP.
- **Lookup.** The cleaned path names a file in the build; the empty path is `index.html`. An existing file is
  served from memory. A miss under `assets/` or with an extension is a plain 404, so a stale page never caches HTML
  as a script. Any other miss gets `index.html`; the client's routes live in the URL hash.
- **The client fits the policy.** No inline script or style in the build, no `data:` URLs
  (`assetsInlineLimit: 0`), the Geist fonts self-hosted from `@fontsource-variable/*` instead of Google Fonts, raw
  HTML off in markdown, and markdown images rendered as links that never load. The prototype's mock transport is
  gone from the client.
- **Build.** `make build` stays Go-only. `make web` runs a frozen pnpm install, `tsc --noEmit` and `vite build`
  with node and pnpm from `mise.toml`. The release script runs `make web` before the Go builds and fails without
  `index.html`. CI has a separate `Web client` job running `make web`.

## Consequences

- The binary grows by the client: about 0.65 MB of JavaScript and CSS plus 0.15 MB of fonts.
- Release builds need node and pnpm. `make build` alone yields a binary that answers `/` with the notice.
- The static files are readable without a token by every local OS user and host-network container that can reach
  the listener. They hold no secrets.
- The token in browser storage is the boundary for the browser, so a script injection in the page is a token theft.
  The policy, raw HTML off and images as links are the defences; a new client feature must keep all three.
- The dev server keeps working unchanged and is still how the client is developed; it strips `Origin` because its
  origin is not the listener's own.
- The client's unit tests, typecheck, build and generated-code check run in the `Web client` CI job. A real
  browser's CSP and CORS enforcement is not exercised in CI.
- Another local user or process can bind `[::1]` on the listener's port when the daemon bound `127.0.0.1`; a browser
  opening `http://localhost:<port>` may reach that server instead. Links and docs use the bound address.
- Reproducing a release's embedded client relies on Vite and rolldown producing the same files from the same lockfile.
- The `Web client` job is not a required check until the owner adds it to branch protection.

## Alternatives Considered

- **A separate port or mux for the page.** Two listeners or two handlers whose guarantees must stay in step;
  ADR-0110 already rejected a second mux with its own authentication.
- **Serving a directory from disk.** A runtime file read the binary does not control, and a client that can drift
  from the daemon it talks to.
- **Requiring the own origin in `api.origins`.** Configuration that every operator must write for no gain.
- **A top-level `web` Go package.** The rot ratchet measures only `cmd` and `internal`, the package would sit beside
  `node_modules`, and Vite's default output inside the project root would delete the placeholder.
- **Building the client in `make build`.** Every Go gate and CI `Verify` would need node.
- **Allowing Google Fonts in the policy.** A third-party request on every page load from a self-hosted daemon, and a
  wider policy for no visible gain.
