# coagent web

The web client for the `coagent.v1` local API (Vite, React, TypeScript, Connect-ES). Screens: the project tree, Home, a project view, a thread with its subagents. The daemon embeds the production build and serves it on its loopback listener (`api.listen`); the dev server is for working on the client.

## Prerequisites

- Node 22.21.1 and pnpm 11.24.0 (`mise install` at the repo root provides both).
- `buf` on PATH, only for `pnpm gen`.

## Commands

```sh
make web                         # from the repo root: frozen install, typecheck, build into internal/webui/dist/client
make web build                   # the same, then a coagent binary that embeds it

cd web
pnpm install --frozen-lockfile   # exact versions from pnpm-lock.yaml
pnpm gen                         # regenerate src/gen from ../api/coagent/v1/coagent.proto
pnpm dev                         # http://127.0.0.1:8888 (strict port); COAGENT_WEB_HOST=0.0.0.0 for the LAN
pnpm build                       # typecheck, then the production bundle in ../internal/webui/dist/client
pnpm typecheck
pnpm test                        # unit tests (vitest)
```

`src/gen` is committed so a build does not need `buf`; rerun `pnpm gen` after any proto change. `make web.gen.check` at the repo root, also run in CI, fails when `src/gen` differs from what `pnpm gen` writes. A binary built without `make web` answers every page request with a notice that it has no web client.

## Dependencies

Every version is pinned exactly (`saveExact`), the lockfile is committed, and `pnpm-workspace.yaml` sets `minimumReleaseAge: 20160` (minutes, 14 days) with `minimumReleaseAgeStrict: true`: no version younger than 14 days can be resolved into the lockfile, and resolution fails instead of falling back. Do not add `minimumReleaseAgeExclude`. No dependency lifecycle script is allowed or needed. The Geist fonts are self-hosted from `@fontsource-variable/*`; the page loads nothing from another host.

## Environment variables (dev server)

- `COAGENT_WEB_HOST`: the address the dev server binds. Default `127.0.0.1`. `COAGENT_WEB_HOST=0.0.0.0` serves the page and the proxy on every interface.
- `COAGENT_API`: where the dev server proxies `/coagent.v1.*`. Default `http://127.0.0.1:7878`. Use `unix:/absolute/path/api.sock` for the Unix API socket.
- `COAGENT_WEB_ALLOWED_HOSTS`: comma-separated extra host names the dev server answers to. Default empty. `localhost` and any IP address are always allowed.

## How it connects

The page calls `coagent.v1` on its own origin. Served by the daemon, that origin is the loopback listener itself, which always allows its own origin (`http://<api.listen>` and `http://localhost:<port>`). The daemon sends the page with a strict Content-Security-Policy: no inline script or style, no `data:` URLs, no other host. Markdown images in agent output render as links and never load.

A background process opens beside its root's thread at `#/s/<root>/process/<id>`; reloading that address opens the same captured output.
A tool call opens at `#/s/<root>/call/<id>` or `#/s/<root>/sub/<subagent>/call/<id>`, with its id percent-encoded.

On the dev server, Vite proxies `/coagent.v1.*` to the daemon, rewrites `Host` to the daemon's address and drops `Origin` (and `Referer`), so the loopback listener's browser guard passes without touching `api.origins`. Streams are not buffered and have no proxy timeout. The bearer token is never added by the proxy: the page sends it as `Authorization` from the browser.

By default the dev server listens on `127.0.0.1` only. With `COAGENT_WEB_HOST=0.0.0.0` anyone on the LAN can reach the page and the proxy, and the token is the only boundary. That mode is plain HTTP: the operator token crosses the network in clear text on every call, readable by anyone who can observe that traffic.

## Daemon configuration

Run `coagent web`: it adds `api.listen` and an operator client `web` to `~/.coagent/config.yaml` when missing,
keeps the token in `~/.coagent/web/token`, restarts the service if the config changed and prints
`http://<api.listen>/#token=…`. Opening that link signs the page in. `coagent install` does the same.
The page keeps the token in the browser profile, which sandboxed sessions on the same host can read: deny the
profile directory in the sandbox rules or open the page from another device.

By hand instead, in `~/.coagent/config.yaml` (see `docs/local-api.md`):

- `api.clients`: at least one entry with `id`, `role` and `token_sha256`. Create it with `coagent token <id>`, which prints the token once and the block to paste. Use `role: operator` for the full UI.
- `api.listen`: a loopback `host:port` literal. The embedded client is served there; the dev server's default `COAGENT_API` points at it too. Not needed with `COAGENT_API=unix:...`, which uses `api.sock` (bound when `api.clients` is non-empty).
- `api.origins`: not needed; the embedded page is same-origin and the proxy sends no `Origin`.

Restart the daemon after editing the config. Open `http://<api.listen>/` and paste the token from `coagent token`.

## Code map

- `src/thread/Status.tsx`: the Status column and the header chip it collapses to; the browser choice uses `coagent.status.column`.
- `src/thread/Processes.tsx`: background Bash processes in Status and their captured output in the split, at `#/s/<root>/process/<id>`.
- `src/thread/CallPane.tsx`: a call's arguments, result and state in the split, over its conversation when opened from a subagent.
- `src/lib/token.ts`: token store (localStorage `coagent.token`), adoption of a `#token=` fragment at load, `forgetToken`, `useAuth`.
- `src/lib/client.ts`: transport (bearer interceptor), service clients, `handleApiError` (Unauthenticated returns to the gate).
- `src/lib/store.ts`: tree state, per-root reads, event stream, root state words, hash routing; `src/lib/send.ts`: operator sends kept in localStorage until `ListInputs` returns them.
- `src/Nav.tsx`, `src/Home.tsx`, `src/ProjectView.tsx`, `src/Thread.tsx`, `src/Subagents.tsx`, `src/Md.tsx` (markdown-to-jsx, raw HTML off, fence attributes dropped, links only to `http`, `https`, `mailto` and `#`, images as links): the screens.
- `src/Boundary.tsx`: a render error shows a message's plain text, or a way back to Home for the whole page, instead of unmounting the client.
- `src/Gate.tsx`, `src/styles/proof.css`: token gate; `src/styles/app.css`: additions to the demo stylesheet.
- `src/styles/demo.css`: the approved design demo's stylesheet, copied verbatim apart from the self-hosted font names; reuse its class names.
- `buf.gen.yaml`: generation template (protoc-gen-es, `target=ts`); the repo's root `buf.gen.yaml` is untouched.
- `src/**/*.test.ts`: unit tests for root state words, thread placement and send matching; `src/test/browser.ts` stands in for the URL and web storage the modules read at load.

int64 fields are `bigint` in TypeScript; convert with `String()` for display.
