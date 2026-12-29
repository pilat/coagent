# ADR-0139: The Telegram manager is parked

- **Status:** Accepted
- **Date:** 2026-12-29
- **Amends:** [ADR-0105](0105-built-in-managers-are-local-api-clients-in-process.md) — no binary links a manager or its in-process connection

## Context

coagent began as a daemon one talked to from Telegram. It is now a server with an admin client
([ADR-0131](0131-agents-run-in-one-docker-box-per-project.md),
[ADR-0136](0136-a-project-holds-a-pipeline-and-a-run-is-one-launch-of-it.md),
[ADR-0137](0137-the-web-client-is-an-admin-client-on-mantine.md)), and the web client and `coagent.v1` are the way in.
The owner wants Telegram out of the product for now and its code kept, so that it can be attached again.

A configured manager could also stop the server. A bot token missing from the secrets file, or a removed provider that
`whisper` names, refused the whole configuration.

`make arch` runs `deadcode` over the binaries. It reports nothing about a package that no binary imports, so an unlinked
package left the reachability check without anyone deciding it.

## Decision

- **Parked** means: kept in the repository, compiled, linted and tested, and linked into no binary. No production path
  constructs a manager, and no configuration key turns one on. Attaching it again is a code change.
- `scripts/parked` names the parked code, one path per line: `internal/managers`, `internal/managers/telegram`,
  `internal/managerdelivery` and `internal/localapi/inprocess.go`, the in-process connection.
- `scripts/check-reachability.sh`, run by `make arch`, fails on an unlinked package the list does not name, on a listed
  package that is linked or gone, on any unreachable function outside the listed file, and on a listed file with nothing
  unreachable in it. `<pkg>test` packages stay exempt.
- An entry is added only on the owner's word, in a PR that says so.
- The `managers:` section stays legal in `config.yaml` and keeps its shape. An unknown field, a wrong type and an id
  shared with an API client still refuse the file. Nothing else in the section does: an undefined token resolves to
  empty, and the checks of ids, drivers and Telegram fields move to `internal/managers`, where `NewRuntime` runs them.
- The server logs one warning that names the configured managers: `managers are parked in this version and are not started`.
  `coagent status` and `GetStatus` use that same sentence for enabled entries. Disabled entries stay disabled.
  Since nothing validates the section at start, status masks registered secrets in ids and shows a driver only by its
  known name `telegram`; every other value, including an empty one, becomes `unknown driver`.
- `coagent.v1` is unchanged. `ChatService`, `ReadEntry`, `GetSessionKilled`, `GetOrchestratorMode`, `ListSkills` and
  `ListSpawnFavorites` stay served for any client, and rows in `chat_focus` stay as they are.

## Consequences

- No results or questions are pushed to a phone or browser; the web client shows them only while its page is open.
- Voice messages and the `/spawn` favorites list have no equivalent in the web client. Browser uploads are capped below
  8 MiB; a larger file must be placed in the project's folder and named in the message.
- Results of runs nobody watches stay in their output log, as before. No code waits for a manager to read them.
- The parked packages can drift from the running product, since only their own tests exercise them. Functions inside them
  are not checked for reachability.
- The bot token of a configured manager is still resolved when it is defined, so it stays redacted and cannot be used as
  a box secret.
- To attach the manager again: construct `localapi.NewInProcess` and `managers.NewRuntime` in `runDaemon`, start it after
  the local API is bound and before readiness, stop it on shutdown, pass it to `startLocalAPI` in place of
  `parkedManagers`, and empty `scripts/parked`. Remove the warning in `logConfigStatus`, and let `resolveSecrets` refuse
  an undefined token again, so that the error names the variable.

## Alternatives Considered

- **Delete the code and restore it from Git.** The owner asked to keep it. Deleted code also stops compiling against the
  packages it uses, and nobody notices.
- **A configuration switch.** The manager would still be linked, and the product would still depend on it.
- **A build tag and a second build.** Every gate would have to run twice, and the tests that use the in-process
  connection would need the tag too.
- **Ignore the section like `sandbox`.** The token would lose its redaction when written inline, and the section's types
  and old-key handling would have to move out of `internal/config`.
- **Keep validating the section on load.** A manager that never starts could still stop the server.
- **Move the in-process connection into `internal/managers`.** `internal/localapi` would have to export the stamping of
  an author for a caller that does not run.
