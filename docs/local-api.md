# Local API

## Socket and protocol

`coagent.v1` is the public Protocol Buffers contract in
[`api/coagent/v1/coagent.proto`](../api/coagent/v1/coagent.proto). ConnectRPC serves its session, output, chat,
discovery, pipeline and configuration services on
`~/.coagent/api.sock`, a same-user Unix socket with mode `0600`, bound only when `api.clients` is non-empty.
It uses HTTP/1.1 and accepts Connect JSON or binary messages and gRPC-Web. There is no TCP listener until
`api.listen` enables the loopback listener: the operator sets it, or `coagent web` and `coagent install` set it.
Unary JSON calls work with `curl`; streams use envelopes and need a Connect, gRPC-Web or `buf curl` client.
The separate `daemon.sock` serves only the tokenless [daemon status](#daemon-status) read.
HTTP requests are bounded to 8 MiB (8,388,608 bytes), including the protocol envelope.

## Loopback listener

A browser cannot open a Unix socket. Set `api.listen` to serve the API socket's same token-guarded handler
on a loopback address. It is off until `listen` is set, by hand or by `coagent web` and `coagent install`, which set
it to `127.0.0.1:7878`; it also serves the embedded [web client](#web-client) and adds no RPC or authority. There is
no TLS or cookie authentication in the daemon. `coagent web` sets `listen` and a client up and prints a signed-in
link to the page (see [Clients and tokens](#clients-and-tokens)).

```yaml
api:
  listen: 127.0.0.1:7878
  origins:
    - http://localhost:5173
  clients:
    - id: browser
      role: operator
      token_sha256: <hash printed by coagent token browser>
```

`listen` requires at least one API client and a canonical loopback IP literal with an explicit port
from 1 through 65535: `127.0.0.1:7878`, `127.0.0.2:7878` or `[::1]:7878`, for example. Hostnames,
wildcards, LAN addresses, IPv6 zones and IPv4-mapped IPv6 addresses are refused. Binding independently
checks the loopback literal even if config validation was bypassed. The loopback listener binds only
after the API socket attaches successfully. A failed bind logs `local_api_start_failed` in the daemon log
with the address in `socket`; the daemon and API socket keep serving.

`origins` requires `listen`. Each distinct entry must be a lowercase `http://host[:port]` or
`https://host[:port]`, without credentials, a path (even `/`), query or fragment. An explicit port must
be decimal 1–65535 without leading zeros, and must omit the scheme default (`80` for HTTP, `443` for HTTPS).
`null` is refused, and `*` is refused anywhere in an origin: origins are exact and wildcards are not supported.
Copy the browser's serialized origin exactly; comparison is exact.

The browser guard runs before the shared token check and Connect handler:

1. The request host (`r.Host`) must equal the bound address or `localhost:<same port>`, case-insensitively.
   An empty or other host gets HTTP 403 before origin or token work. This stops DNS rebinding: an attacker's hostname is
   still in `Host` after rebinding, and the attacker controls neither the literal address nor `localhost`.
   For an absolute-form request line, Go takes the request host (`r.Host`) from the request target,
   and the guard checks that value.
2. A present `Origin` must be the listener's own (`http://<bound address>` or `http://localhost:<same port>`)
   or match an entry exactly. `Origin: null` is always refused. Host and origin refusals have the same plain
   `forbidden` body and no CORS headers.
3. An `OPTIONS` request whose path starts with `/`, with an allowed origin and
   `Access-Control-Request-Method`, is answered with HTTP 204 and no body or token check. Known and unknown
   paths receive the same static response. The browser enforces the allowed method and header lists.
4. Other requests from an allowed origin receive CORS headers before the token check, so a browser can
   read an authentication refusal. Every call needs `Authorization: Bearer <token>`.

`OPTIONS *` and `OPTIONS` without the requested-method header fall through to authentication.
With no `Origin`, the origin check passes and the request needs the token as on `api.sock`.
`DaemonService.GetStatus` is not served here: a token gets HTTP 404; no token gets 401.

Preflight responses carry these exact CORS values, with the allowed request origin echoed:

```text
Access-Control-Allow-Origin: <origin>
Access-Control-Allow-Methods: POST
Access-Control-Allow-Headers: Authorization, Content-Type, Connect-Protocol-Version, Connect-Timeout-Ms, Grpc-Timeout, X-Grpc-Web, X-User-Agent
Access-Control-Max-Age: 7200
Vary: Origin, Access-Control-Request-Method, Access-Control-Request-Headers
```

Actual responses with an allowed origin carry:

```text
Access-Control-Allow-Origin: <origin>
Access-Control-Expose-Headers: Grpc-Status, Grpc-Message, Grpc-Status-Details-Bin
Vary: Origin
```

Neither response sends `Access-Control-Allow-Credentials`; requests without an origin get no CORS headers.
The [Connect CORS documentation](https://connectrpc.com/docs/cors/) describes the protocol headers.
No `Access-Control-Allow-Private-Network` answer is provided; public pages may meet the browser's own
local-network permission prompt. The listener's own origins are always allowed; list every other browser caller
in `origins`.

For connect-web, use `createConnectTransport` with `baseUrl: "http://127.0.0.1:7878"` and an
[`Authorization` interceptor](https://connectrpc.com/docs/web/interceptors/) that sets the bearer token on
each request. Unary and server-streaming calls use browser `fetch` over HTTP/1.1. Tests prove streaming
with generated Go clients and browser-like headers; they do not exercise a real browser's fetch or CORS enforcement.

```sh
curl http://127.0.0.1:7878/coagent.v1.SessionService/ListSessions -H "Authorization: Bearer $COAGENT_TOKEN" -H 'Content-Type: application/json' -d '{}'
```

A tunnel that changes the destination port, such as `ssh -L 9000:127.0.0.1:7878`, produces a refused
`Host: localhost:9000`. Keep the port (`-L 7878:127.0.0.1:7878`) or set `Host` at the proxy.

On TCP the 256-bit token is the only boundary: every local OS user and every container in the host network
namespace can connect.
If another local OS user binds the `api.listen` port before the daemon does, they receive whatever a browser
sends there, including its bearer token; the daemon only logs `local_api_start_failed`, so a failed bind in
the log means do not use that port.
There is no peer-UID check, rate limit or token lockout. A session's box reaches
neither the host's loopback listener nor `api.sock`. Remote access belongs to the operator's
tunnel or proxy. See [ADR-0110](adr/0110-an-opt-in-loopback-listener-carries-the-local-api-for-browsers.md).

### Web client

After the guard's host and origin checks, `GET` and `HEAD` whose path does not start with `/coagent.v1.` are
served from the web client embedded in the binary, without a token; every other request meets the token check.
Open the link `coagent web` prints, or open `http://127.0.0.1:7878/` and paste an operator token. The page keeps the
token in `localStorage` and calls `coagent.v1` on its own origin, so it needs no `origins` entry. Every static response
carries `X-Content-Type-Options: nosniff` and `Referrer-Policy: no-referrer`. The page carries this policy:

```text
Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'nonce-…'; img-src 'self'; font-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'
```

The nonce is fresh for every page response and permits the style elements Mantine writes. `script-src` stays
exactly `'self'`; every other response, including assets, missing files and the not-built notice, keeps
`style-src 'self'` without a nonce. The build's `licenses.md` is embedded and served beside the page. See
[ADR-0137](adr/0137-the-web-client-is-an-admin-client-on-mantine.md).

A menu opens Projects, Pipelines, Runs, Sessions, Environments, Secrets, SSH names, Providers and Models. Projects includes the folders
of live sessions even when discovery leaves them out. A project opens on Pipelines and also has Runs, Sessions and Environment tabs.
Pipelines lists every visible project's stored pipelines and opens the canvas editor with settings as literal text.
Blank pipeline and the Implement, check, push
example are unsaved drafts until Save. The editor adds and connects AI, Bash, Python and Node blocks, names the pipeline
in the page's heading and edits its image, inputs and schedules in Run starts. Save sends the
whole document with its revision and shows the server's problems on the drawing. Undo includes Discard; leaving with
changes asks, and a stale save offers loading the other version or keeping this draft for the next Save. Removing asks
first and preserves existing runs. New run keeps the pipeline version shown in the form and checks it against the
saved version before its first send. After a lost answer, Start repeats the same request and key without rereading
the pipeline. An edit of the form makes a new key. After a definite refusal or an invalid argument, Start checks
the pipeline again. A changed or removed pipeline leaves Start off until an edit or a separate click on Use this pipeline.
`StartRun` accepts a pipeline ID without a revision precondition, so a save between
the reread and the start can still change which stored revision the server launches.
Runs uses `ListRuns` and opens the stored pipeline, executions, paths taken, script output and links to the AI sessions.
An ended run can continue from a reached block through `RunAgain`. The client rereads the run after every answer,
including an error. Today's pipeline can start a fresh run with the previous inputs.
A project's Chat tab opens its one chat through `OpenProjectChat`; the client starts no other conversation.
New project registers a named, existing or temporary folder and opens its chat without starting work.
Environments names the pipelines using each box and offers Create box for an image they name before its box exists. It shows
running and stopped boxes, copyable short container ids, their images and the default image, with filtering
and actions to create, stop, recreate or remove boxes. A project's Environment tab has the same actions. Secrets adds names, changes
allowed hosts and removes entries, with a way to keep an entry until its removal takes effect. These calls have
no field for a secrets-file entry's value; images, secret names and hosts are shown as written.
SSH names lists, adds and removes the names of `box.ssh` the same way, with the user and port the server found for each
or the reason why boxes cannot use it, and the command that checks a name on the server's machine.
Saved settings and settings in use have distinct marks; the bar under every page's
header names changes waiting for a restart and offers Restart or Discard changes.

The global pipeline table follows project discovery's visibility. A registered folder outside that listing is read
with `ListPipelines.work_dir` before a project page or box claims absence or usage. Model removal reads each folder
known through projects, live runs or pipelines already read; an otherwise unknown hidden project cannot be listed. Scoped answers
stay local; failed pipeline reads retain their documents and offer Try again. Global pipeline reads retry with periodic
full reads, independently of projects and sessions. Unsaved drafts survive those reads; the editor refreshes pipelines
after its own save or removal, including an explicit folder read for a project outside the global listing.

A session's page shows only the conversation in its address. When a live session is replaced by `/clear`, it
carries unsent work and opens the replacement after pending sends settle. A cleared session opens read-only with a
continuation link. Ended and resting sessions read stored facts. A message wakes a resting session. Reads of process
output and sent-file downloads are explicit actions that can start the project's box.

Files under `/assets/` are named by content hash and cached as `public, max-age=31536000, immutable`; everything
else is `no-cache`. A missing file under `/assets/` or with an extension is a plain 404; another path gets
`index.html`. A binary built without `make web` answers every such request with a 404 notice saying so. See
[ADR-0119](adr/0119-the-loopback-listener-serves-the-embedded-web-client.md).

Paste a screenshot or copied file into any message box, or use its file picker. Files upload when the message
is sent, and a message may contain files alone. The browser reserves 4 KiB of the 8 MiB request for the envelope
and sends file bytes with the binary codec; sent-file downloads use it too, while other calls remain JSON. A file interrupted by a page reload
is marked not sent: discard that message and add the file again. Put a bigger file into the project's
folder and write its path.

A session's sent file appears on the run's page with its stored name, size and a Download button. The browser
reads all parts before saving, shows progress, and leaves nothing saved if a read fails. Pictures download
as files with their exact bytes; the run's page does not show them inline.

## Daemon status

`~/.coagent/daemon.sock` is always bound, including before configuration exists, as a same-user Unix socket
with mode `0600`, unlinked on shutdown. It serves only `coagent.v1.DaemonService.GetStatus` and requires no
token. Every other procedure returns HTTP 404 / `Unimplemented`, even during startup. `GetStatus` is served
only here, outside the six services on `api.sock`. Connecting successfully
is the liveness check; there is no separate ping.

```sh
curl --unix-socket ~/.coagent/daemon.sock http://localhost/coagent.v1.DaemonService/GetStatus -H 'Content-Type: application/json' -d '{}'
```

Connect JSON uses lowerCamelCase names, encodes int64 values as strings, and omits zero and default values:

```json
{
  "binaryVersion": "0.4.2",
  "bootId": "9f3c1a7b0e5d2846",
  "pid": "41337",
  "uptimeSeconds": "8040",
  "configPath": "~/.coagent/config.yaml",
  "configPresent": true,
  "providers": [
    {"name": "work", "driver": "anthropic"}
  ],
  "modelCount": "3",
  "search": "tavily",
  "managers": [
    {"id": "telegram-main", "driver": "telegram", "enabled": true,
     "error": "managers are parked in this version and are not started"}
  ]
}
```

`boot_id` (`bootId` in JSON) names this run of the daemon, not the binary. A config apply restarts the daemon
on the same socket, so compare boot ids for inequality to distinguish the new run from the old one still
draining. Version, pid and uptime cannot do that. The id is opaque and stable for the process's lifetime.

`config_present: false` is legal before the operator writes a valid `config.yaml`. Its JSON field,
`configPresent`, is then omitted, as are providers, models and managers. An empty `default_model` is likewise
omitted as `defaultModel` in the example. `stale_models` lists models their catalog no longer lists.

`search` renders the integrated-search state: `tavily`, `searxng (<base_url>)`, `native (openrouter)`,
`disabled`, or absent when unconfigured.

`managers` lists the entries of the configuration's `managers:` section. This version starts none of them:
`running` is always false and an enabled entry's `error` is `managers are parked in this version and are not started`
([ADR-0139](adr/0139-the-telegram-manager-is-parked.md)). An undefined token or an invalid entry does not refuse
the start; an unknown field, a wrong type or an id shared with an API client still does.
Status masks registered secrets in manager ids. The driver is `telegram` only for that known name; every other
configured value, including an empty one, is shown as `unknown driver`. Disabled entries remain disabled.

The socket answers from the bind. Until startup finishes, `GetStatus` returns `Unavailable` with
`daemon is starting`.
`coagent status` prints the response and keeps three exit codes: **0** running, **2** not running or starting,
**1** could not ask. A booting daemon prints `daemon starting — not answering yet` and exits **2**.
The CLI bounds the whole call, including its dial, to three seconds; a connected but silent daemon also
reads as starting. Other errors after connecting print an older-binary hint recommending
`sudo coagent restart` and exit **1** ([ADR-0109](adr/0109-status-is-a-coagent-v1-call-on-the-control-socket.md)).

### Single instance

The daemon holds an exclusive `flock` on `~/.coagent/daemon.lock` for its whole
life. Only the lock holder may remove a stale socket and bind. A second daemon
exits immediately — two processes on one SQLite file under WAL corrupt each
other, and two socket owners make "which daemon answered?" unanswerable. The
lock is advisory and released by the kernel on death, so a crash never leaves one
nobody can clear.

## Clients and tokens

Run `coagent token <id>` without a daemon or config. The id must match `^[a-z0-9][a-z0-9_-]{0,31}$`.
The command prints the plaintext token once, followed by this config shape with its actual hash:

```yaml
api:
  clients:
    - id: my-client
      role: operator
      token_sha256: <64 lowercase hex characters>
```

Paste the printed block into `~/.coagent/config.yaml` and restart. Client ids must be unique and distinct
from manager ids because operator clients key chat rows; hashes must be unique. Roles are `operator` and `app`.
Every request on `api.sock`,
RPC or not, is refused without a valid token in `Authorization: Bearer <token>`.
Config keeps only the token's SHA-256.
Removing the entry and restarting revokes it. Every operator client reaches every root;
each keeps its own chat focus and cursor. An app holds delegated authority and keeps no chat.

`coagent web [--new-token]`, run as the login user, provisions the web client without hand edits. It adds
`api.listen: "127.0.0.1:7878"` when `listen` is absent (refusing if that port cannot be bound) and an operator client
`web`, or replaces that client's `token_sha256`, by inserting or replacing whole lines: comments, blank lines and
every other section stay byte for byte. The edit is staged and committed like a `/config` edit, with a backup and
boot rollback. The plaintext token lives in `~/.coagent/web/token` (0600) and is reused while it matches the hash;
`--new-token` replaces it. With the service installed, a change restarts it through `sudo`; the command then waits
for the daemon and the listener and prints `http://<listen>/#token=<token>`. The page stores the token and removes the
fragment from the URL. `coagent install` does the same before and after its own restart. A `web` client with role
`app` is refused and left alone, and an `api` section in flow style or built from aliases or merge keys is refused
with a request to rewrite it in block style. The directory `~/.coagent/web/` is not in a box; a token an
earlier build kept at `~/.coagent/web.token` is moved there. The browser keeps its copy in `localStorage`
and the history entry of the `#token=` link. A box can read a browser profile or another client token file
only if it lies in the project's folder
([ADR-0120](adr/0120-coagent-web-provisions-the-browser-client.md)).

`operator` names the person who owns the machine and `config.yaml`. Its input is human input,
including session commands and `/config`; the host stamps its source, never the request.
A read-only host mount still permits connecting to a Unix socket, so socket mode alone is no boundary.
An operator client's plaintext token file is not in a box unless it lies in the project's folder.
A holder that can reach the local API can send `/config` to every root and edit config, or use the chat,
session-setting and discovery calls on every root.
See [ADR-0104](adr/0104-the-local-api-is-the-two-durable-ledgers.md) and
[ADR-0105](adr/0105-built-in-managers-are-local-api-clients-in-process.md).

To delegate to a program, change the printed `role: operator` to `role: app`. Add `projects` when the delegation
should reach only named work directories; omit the key to reach every project. An explicit empty list is refused:

```yaml
api:
  clients:
    - id: build-program
      role: app
      token_sha256: <64 lowercase hex characters>
      projects:
        - /absolute/project/path
        - /another/project
```

Each project must be an absolute, cleaned path with no duplicates; the paths need not exist at config load.
`projects` is refused on an operator. Project scope compares registered work directories, never project names or
session ownership. It covers a root by its project's work directory. Reads and writes both use that rule;
lists omit roots and projects outside the project scope. Such a root returns `session N not found`, identical
to a missing id; unknown and out-of-project-scope create paths both return `no project at "<dir>"`.

A project that is a subdirectory of its repository covers only roots in that folder. For symlinked paths, list
the work directory as the daemon registered it (`filepath.Abs`).
Project scope limits access through coagent; each session works in its project's box and sees the files there.
This is a single-tenant delegation, with no owner or tenant visibility rule.

## Calls

- `SessionService.CreateSession` takes an absolute `work_dir` and optional configured `model` id;
  a nonempty `worktree_name` is refused. `work_dir` must be an existing directory: a missing path is refused with
  `directory "<path>" does not exist`, and a file with `"<path>" is not a directory`, before registration.
  An operator's first session there registers the project. It creates an empty root in `work_dir`;
  send the first input separately. Retrying a lost
  create response can leave an extra empty root. An app may create only in an existing, visible registered
  project within its project scope. Its model is the default or a tagged
  candidate, at that model's default effort. Creation requires four free runner slots.
- `SessionService.OpenProjectChat` takes the registered project's absolute `work_dir` and returns
  the project's current `session_id`. Concurrent openings return the same live root. Creating it selects
  the default model and leaves it dormant in the default box until input. `/clear` makes its replacement the
  project's chat. After `/kill`, the next opening creates another root. Missing directories or registrations
  are refused, and a relative path returns `InvalidArgument`. The call requires an operator.
- `SessionService.UploadFile` takes a positive `session_id`, `name` and nonempty `content` bytes, and returns
  `path`. It follows replacements and is authorized as a send, including project scope and the refusal to upload
  to the project's chat from any app. The daemon keeps the named file beneath
  `~/.coagent/processes/project-<id>/input-files/<session>/<random>/<name>`, where that project's box
  can read and change it. The last element of the returned path is the file's name. Files are not deleted.
  A client's name shapes only the last path element and is reduced to Unicode letters, combining marks, digits, `.`, `_`,
  `-` and ASCII space, with every other character replaced by `_`.
  An upload is one unary call. The HTTP bound covers the whole request: use binary for nearly 8 MiB of file;
  JSON's base64 encoding leaves about 6 MiB. An oversized request is `ResourceExhausted` with `8388608` in the
  message; a client sending much more may see a closed connection.
- `SessionService.SendInput` takes `session_id`, `text`, optional `file_paths` and a client-chosen `idempotency_key` of
  1–128 bytes. Reuse a key only to retry the same input. Keys are per root and author: two clients may use the same
  key without colliding. Text may be blank only when files are named. Each path is absolute, has no control
  characters and names a regular file in the root's box. An operator may name any such file; a file that
  is not in the box is refused as missing. An app may name
  only files uploaded to the root's project with `UploadFile`. Outside paths are refused before the daemon looks at
  them. A link out of the directory is refused in the same words as a missing or non-regular file. The daemon
  appends a note with each file's name, actual size and path after the typed text; the model opens it with its own
  tools. An operator-named file is not copied; a tool reads whatever bytes are there when it opens it.
  Read-only and immediate session commands refuse files, for example `/stop takes no files`; `/skill` can take them.
  An operator sends human input; an app sends a sent message, with session commands kept
  as plain text. The model sees `[Message from the program "<id>" — sent through the local API, not by the human]`
  before the text; the chat shows `↪ from app <id>`. An inserted sent message from the creating app names an
  untitled root when its text yields a title, or from the first file's name when the input contains only files.
  Text beginning with `/` leaves it untitled, so a later message can
  name it; a `/clear` successor is eligible again. Existing titles, including human-set titles, are preserved.
  An accepted send runs to completion even if the client disconnects or its deadline passes. Uniqueness is
  per root, through the inbox delivery key `user:<author>:<key>` or `app:<author>:<key>`; a retry never appends twice.
  Rows from before the upgrade retain `user:<key>`, so a retry crossing that upgrade can append once more. A repeated key
  answers OK once the input is on the root. It does not report whether a command finished; the tail does.
  A replaced root resolves to its successor. For operator command input, a retried `/clear` that already replaced
  the root clears its
  empty successor too, and a retried `/kill`, or `/stop` while the root is still stopping, is refused because
  the root no longer accepts input. If the first send persisted but could not start the runner, a repeated
  key succeeds without starting it; fresh input or restart resumes it. A retry whose named file has disappeared
  is refused even when the first send landed.
- `SessionService.StopSession` and `KillSession` take a positive `session_id` and return the root the command
  reached, following `/clear` replacements. For an operator they enqueue the human `/stop` or `/kill`. An app
  may end only roots it started; another root returns `session #N was not started by this app; you can stop or
  kill only sessions you started`. The host writes the fixed command with app provenance; acknowledgements end
  `— asked by app <id>`. Accepted commands outlive a disconnected client. The response
  distinguishes neither "nothing to stop" nor "already killed"; read the tail and turn outcome for the effect.
- `SessionService.GetTurnOutcome` takes a positive `session_id` and returns the newest root's `session_id`
  plus `over`. It reads durable pending input, background wake sources and runner state. A new empty root,
  parked root, or killed/terminating root is over; a running, waiting or stopping turn is not. Every root waiting
  for admission is not over, even with no pending inbox row. For an errored root, fresh app or scheduled input
  received after the recorded error keeps `over` false, even before the wake goroutine processes it.
  Input received during the failed run does not restart it and remains
  compatible with `over=true` once no runner or admission wait remains.
- `OutputService.TailOutput` takes `session_id` and `after_id` (0 for the whole log). It catches up, then
  follows live, continuing through `/clear`. It ends cleanly only after a killed root's last row. Each row
  has its own `session_id`. Keep the `session_id` and `id` of the last row received and use that session id
  for both tail and send: an id 16 or more replacements old stops resolving. Rows a replaced root commits
  after replacement are not streamed. Runtime state is best effort, sent only on change; a missed wake delays
  output until a fallback read. The client holds its cursor; reconnecting does not replay rows at or below it.
- `OutputService.GetOutputFile` reads a sent file by its announcing row's `session_id` and positive `output_id`,
  authorized exactly as `ListOutput`, including app project scope. It takes a nonnegative `offset` and
  `max_bytes` from 1 through 1048576. `content` contains the exact bytes and `omitted_bytes` counts those
  after this part; continue at `offset + len(content)` until none remain. An offset at the end returns
  no bytes; one past the end is refused as `read output file: output <id>: offset exceeds sent file size <size>`.
  Missing rows and rows without a file have the same refusal, `read output file: output <id> has no file`.
  A missing copy is `read output file: the sent file of output <id> is no longer on disk`; a different type,
  size or a copy reached through a link at or beneath its project's directory is refused as
  `read output file: the sent file of output <id> has changed on disk`, without a path.
  A file is an ordinary `MESSAGE`/`NOTICE` row with `file.path` and `file.size_bytes`, unset on other rows.
  Its text is `📎 name (size) → <copy path>`; the stored name is the path's last component. Clients never submit a path.
  `send_file` sends any regular file that the session's box can read. It opens the file without blocking on
  a pipe, checks the bytes through that handle and copies the same bytes. It refuses empty files, files over
  50 MB and literal matches of credentials registered from coagent's configuration; encoded, compressed or
  unregistered ones are not found. The copy is kept indefinitely, and later edits to the source do not
  change it. A command in the box can still change the kept copy.
- `SessionService` also serves session reads and settings. `ListSessions` lists the live roots,
  newest activity first, each with project, title, work directory, model and effort, persisted status,
  schedule flag, last activity, a one-line preview of its newest output row, runtime state
  and `turn_over` as `GetTurnOutcome` reports it: one call feeds a session list. An optional `limit` pages
  it; `has_more` means ask again with the last root's `last_activity` and `id` as `before_activity` and
  `before_id`. `worktree_name` is always empty; a root is listed under its own project.
  `project_work_dir` is the directory of the project that `project_name` names, equal to `work_dir`.
  Clients group roots by this directory rather than the name.
  `project_chat` marks the project's current live chat. The web client shows it on the project's Chat tab.
  A quiet block's root is omitted only when its run ended more than 24 hours ago and its own `updated_at`
  is older than 24 hours, with no pending input and no active, suspended or stopping status.
  The root stays readable at its address, in `ListSessionDetails`, and eligible for titles, focus and project
  visibility. Later input or running its run again brings it back.
  `ListSessionDetails` lists every root, killed ones included, with its title, project's name, creation time
  and its end time when recorded. Its `project_chat` flag is true only for the current live chat.
  Both session lists carry `run_id`, 0 for an independent session;
  `GetSessionKilled` reports whether a root has been killed. `SetSessionModel` switches a root's
  model and reasoning effort; `SetSessionTitle` renames a live root. `GetOrchestratorMode` checks the live root and scope, then returns false.
  `SetOrchestratorMode` returns `FailedPrecondition` with `orchestrator mode no longer exists; a project's chat steers its runs`.
  Both calls and the always-false `orchestrator` fields are deprecated.
  Each `ListSessions` row also carries `context_tokens`, the root's last provider-measured request on its current
  model, and `context_window`, that model's window, both in tokens and 0 when unknown; `ListModels` carries
  `context_window` too. Lifetime cost is not on the row: it is a per-tree sum.
  `last_ask_sender` says whom the root's answer belongs to: the sender of its newest pending or model-accepted
  human, app, session, run or scheduled input. `last_ask_sender_session_id` names the project chat or the session
  that sent an old input.
  Completion facts, run-end notices, call results, handled commands and dropped input never count.
- `SessionService.GetSessionStatus` returns what `/status` renders for a root, as data, authorized as `ListOutput`.
  `context` holds `used_tokens` and `window_tokens`, the `output_reserve_tokens` kept for the response and the
  `compaction_at_tokens` where compaction fires. While a runner is live, `used_tokens` is the compaction projection
  (`approximate` when no provider measurement backs it) and `parts` is a len/4 estimate of the next request by part
  (system prompt, tool definitions, compaction summary, user, assistant, tool calls, tool results, images); the
  parts need not sum to `used_tokens`, and each part's `source` is `LIVE`. An idle root reports its last measured
  request with `live` false (or, never measured on its current model, the sum of its parts with `approximate`) and
  the same parts: conversation parts are estimated the same way from its stored current context (`STORED`); system
  prompt and tool definitions are the sizes its runner last recorded whenever they changed (`REMEMBERED`, dated by
  `remembered_at`), or, for a root never recorded, one `UNMEASURED_OVERHEAD` part (`REMAINDER`): the last measured
  request minus the estimate of the conversation it carried, never negative. `context` is absent when the model's
  window is unknown or nothing is in context. Tokens and USD `cost_usd` are lifetime sums over the whole root
  tree, cache reads and writes included in `prompt_tokens`. `budget` is the one-shot budget record when one exists.
  Subagent counts, running background processes (never their command text), TODOs, waits, iterations, the episode
  start and the root's environment (work directory, model, effort, agent type,
  `sandbox_enabled` (always false), the enabled MCP server names and the work directory's checked-out `branch`)
  complete it. It costs one `/status` capture and one git branch read by the tree's agent: the call starts that agent when none runs and waits up to 10 seconds for its answer once it is attached. `branch` is empty when the read fails.
- `SessionService.ListInputs` pages backwards through the human, app, session, run and scheduled inputs a
  root received, slash commands included: `limit` 1–100, `before_id` 0 for the newest page, then the first id
  received; inputs are oldest first and `has_more` means older ones remain. Ids are inbox ids, a separate id space
  from output ids, so a client merges the two by `received_at` and `created_at` and keeps its tail cursor on output
  ids. `sender` names who sent it; `sender_id` carries the manager or API client id for human input and the app id
  for app input. `sender_session_id` and `sender_name` identify the sending session. Completion facts, call results and
  signals are not listed. Inputs that were handled, rejected or cancelled without an idempotency key (a `/stop`
  through `StopSession`, a sent message dropped by `/stop`) are not listed: no index covers them. A
  page seeks partial indexes below `before_id`, so its cost does not grow with the root's history.
  `SessionInput.text` is the sender's typed text, without the file note, and `files` lists each file's `path`
  and `size_bytes`; the last path element supplies its name. Inputs written before this field keep their note
  in `text`. An input containing only files has empty `text` and a nonempty `files` list.
  A send through a manager or operator client fires an `ACTIVITY` hint for the root; other senders' input shows up
  through the hints of the turn it starts. Re-read the newest page on a hint.
- `SessionService.ListSubagents` lists every subagent of a root at all depths, oldest first, authorized
  as `ListOutput`. `task_call_id` is the spawning `ToolCall.id` in its parent's conversation.
  Descriptions and result previews have registered secrets masked before clipping. Each carries its
  `rounds`, oldest first, the last being the current one; there is no separate round counter or finish
  time. A round leaves the caller's conversation at the call that handed over work: `from_session_id`
  names the caller, `from_output_id` the root step row whose tool trail shows the `task` or
  `send_to_subagent` call when the caller is the root, and `from_round` the caller's round when it is a
  subagent. It rejoins the parent's conversation where the parent accepted the result: `to_output_id` is
  the root's first output row after that acceptance when the parent is the root, 0 until one exists;
  `to_round` is the parent's round when the parent is a subagent. A `WAKE` round was reopened by the
  subagent's own background process or subagent result and has no caller. A `STOPPED` round delivers
  nothing; `delivered_at` without a `to_output_id` after the parent ended means the delivery was
  suppressed. Rounds marked `reconstructed` were rebuilt at upgrade from older records: there an unset
  time, a 0 anchor, `UNRECORDED` start or `UNRECORDED` end means the fact was never recorded, not that
  it is pending. A non-message output row (a stop notice, a signal row) committed between the acceptance
  and the next step may sit on either side of the rejoin; step and answer rows are exact. A running
  subagent carries `latest_tool_call`, its newest stored tool call as a tool trail line shows it (a
  batch's last inner call), with its call state unspecified; it costs one indexed lookup per running
  subagent inside the same read.
- `SessionService.ListSubagentMessages` pages backwards through one subagent's conversation; subagents
  publish no output rows. `subagent_id` is the subagent's own session id; `limit` 1–100, `before_id` 0
  for the newest page, then the first id received; entries are oldest first and `has_more` means older
  ones remain. Ids are message ids, a third id space. It is authorized as `ListSubagents` for the
  subagent's root; a root id, an unknown id or a subagent of a root outside an app's scope is not found.
  An `ASSISTANT` entry carries its text and its `tool_calls` as tool trail lines with their result
  states; a `TOOL` entry the tool, the call id it answers, the error flag and its result clipped to 400
  characters; a `USER` entry is input as the model received it (the task prompt, a follow-up, a result);
  a `SUMMARY` entry is a compaction summary. Other text is clipped at 4000 characters, with `clipped`
  set. Every entry's text has registered secrets masked and invalid UTF-8 replaced before clipping,
  including user input and summaries. Entries compaction removed from the model's context are still
  served, marked `compacted`. `round` places each entry in the subagent's `rounds`, from the message
  that accepted each round's opening input; it is 0 where a reconstructed round's opening was never
  recorded. Subagents raise no wake hints of their own: re-read the newest page on the root's hints and
  periodically while it runs.
- `SessionService.GetToolCall` reads one stored call by `session_id`, the exact root or subagent that
  made it, and `tool_call_id`. It returns `tool_call` as one trail heading plus `arguments` and the
  stored textual `result`. A batch stays one `batch` call with all its arguments and its whole result.
  `max_bytes` is 1–1048576 and bounds the arguments and result separately from their start, at a
  character boundary. Both texts have registered secrets masked and invalid UTF-8 replaced first;
  `omitted_argument_bytes` and `omitted_result_bytes` count the bytes left out of those masked, valid
  texts. `tool_call.state` is `PENDING` while no result is stored (including a call whose session ended
  first), `COMPLETED` when a stored result has no error mark, or `FAILED` when it does. Refused, skipped
  and stopped calls can be failed; one failed call inside a batch fails the batch. A foreground `task`
  whose subagent failed is completed because its stored result has no error mark; `Subagent.state` says
  the rest. The first result after the response carrying the call determines its state, even after a
  later assistant response. An unknown id, another session's call or an id carried by more than one
  accepted response returns `tool call <id> not found`. Authority follows `ListOutput` for the named
  session's root, including an app's project scope; an unknown or foreign session is not found. Only
  registered secrets are masked. In arguments, complete JSON strings are decoded before masking, so JSON
  escapes do not hide a secret; complete strings are handled even in an incomplete document. Other text is
  matched literally. Masking cannot recover a secret cut in storage or decode JSON escapes embedded inside
  result text or an argument string. Stored messages, the model's own view and root output-log text
  stay unchanged.
- `SessionService.ListBackgroundProcesses` pages backwards through background Bash processes of
  `session_id`, a root or subagent, and its subagents at every depth. Foreground calls are excluded.
  `limit` is 1–100; `before_id` is empty for the newest page, then the first process id received.
  Entries are ordered by process id, oldest first; `has_more` means older ones remain. States are
  `running`, `completed`, `failed`, `timed_out`, `output_limit_exceeded`, `output_drain_timeout`,
  `cancelled` and `interrupted`. `ended_at` is unset while running; `exit_code` is set only for
  `completed` and `failed` (-1 for a signal). `tool_call` is the starting call as the tool trail renders
  it, redacted and clipped; it stays unset when the stored id yields no call or several trail lines,
  such as a batch. Its call state is unspecified because this read does not look up the result.
  Authorization follows `ListOutput` for the named session's root, including an app's project scope;
  unknown or foreign sessions are not found. There is no stream: re-read while processes run.
- `SessionService.GetBackgroundProcessOutput` takes the same root or subagent `session_id`, authorizes
  it before looking up `process_id`, and refuses a process outside that session's subtree exactly as an
  unknown process. It returns the process with the same fields as the list and the last `max_bytes`
  (1–1048576) of captured output as bytes with registered secrets masked. A secret crossing the window's
  start is omitted whole. `max_bytes` and `omitted_bytes` count captured bytes; the latter counts bytes
  preceding the first captured byte returned, before masking changes its length. The row is read before
  the file, so a terminal row means capture was complete when observed. `output_bytes` can lag while
  running and remain too low for `interrupted`. A missing output file is refused; every output-read
  error describes the failure without exposing the file's path. This read has the same root and
  project-scope authorization as the list, and no stream; clients re-read until the process ends.
- `OutputService` also serves bounded reads and wake hints. `ListOutput` returns up to `limit` rows of a root
  above `after_id`, oldest first. With `newest` it returns the newest `limit` rows instead, and with
  `before_id` the newest `limit` rows below that id, so a client opens a root at its end and pages back
  toward the beginning; rows stay oldest first. `has_more` reports rows beyond the page in its direction.
  A project's chat receives a `🔔` notice when a run it started ends. Its `signal_run_id` names the run.
  An old session outcome row has `signal_session_id`, read from the inbox's `signal_target_id`.
  The host's `↪ from` copy of a sent message carries `input_id`, the `ListInputs` id it mirrors.
  A `STEP` row carries `tool_calls` in tool trail order, each with its stored call id and result state.
  A batch's inner lines share its id and state. Other rows carry no calls. A step is published before
  its calls run, and storing their results raises no wake hint: re-read it with `ListOutput` when the
  next row arrives, using the step's own `session_id`, `after_id` equal to its id minus one and `limit`
  1. This also works across `/clear`.
  Tail from the id of the newest row received. `ReadEntry` returns the newest renderable rows and newest output id from one
  read, oldest first, leaving out `session_opened` and `session_replaced` rows. Both require `limit` in 1–100.
  `StreamSessionEvents` streams root ids with activity or heartbeat, never content. Its first event is `ACTIVITY`
  with `session_id` 0: the subscription is live, so state read after it misses no later change. Hints may be
  dropped under load; re-read state on any event and periodically.
  Wake hints are unfiltered even for a project-scoped app: every root's activity id is visible, without content.
- `ChatService` keeps one chat's focus and delivery cursor as durable server state. `BindChat` creates its row,
  preserving an existing focus and cursor. `GetChatFocus` returns the focused root, or 0;
  `GetChatCursor` returns focus, cursor and whether entry has been acknowledged. `EnterChat` acknowledges entry
  at `newest_id` while `session_id` is the focus and entry is still owed. `AdvanceChat` moves the cursor to
  `output_id` while `session_id` is the entered focus and the cursor is below it. `SetChatFocus` focuses a live
  root and resets the cursor, owing entry. `ResetChatFocus` clears focus and cursor while focus is still
  `from_session_id`.
- `DiscoveryService` lists what the caller can start work with. `ListModels` lists configured models;
  `ListSkills` lists a root's disk and marketplace skills; MCP skills are not listed there,
  while the root's own in-session `/help` lists its visible MCP skills.
  `ListCommands` lists the slash commands the daemon handles when they arrive through `SendInput`, from the
  same table its dispatch reads, plus the root's `ListSkills` set typed as `/skill <name>`; it carries the same
  root check and authorization as `ListSkills`. Both answer `Unavailable` when the tree's agent gave no answer; ask again.
  `takes_arguments` false means only the exact text is the command;
  `read_only` commands are answered without the model and do not wake a stopped root; `immediate` ones act when
  sent, even mid-run. Manager navigation (`/new`, `/switch`, `/model`, `/title`, ...) is not session input and is
  not listed.
  `ListProjects` lists registered, non-hidden projects whose directories exist, most recently active first,
  each project's own roots determining its activity.
  Each project's `work_dir` identifies its directory; two projects may share a name. `under_projects_root`
  says the directory is directly under the projects root, where `CreateProject` creates and opens projects
  by name. Start in a listed project by passing its `work_dir` to `CreateSession`. For an ordinary project
  without `under_projects_root`, `CreateProject` with its name opens or creates a different folder,
  `<projects root>/<name>`.
  `ListSpawnFavorites` lists configured favorite project paths. `CreateProject` creates
  a folder project under the projects root, or opens an existing one, and returns its `path` and `name`.
  With an absolute `work_dir`, it registers an existing folder instead; `name` and `temporary` must then be unset.
  This uses the same folder check as `CreateSession`: missing paths and files are refused, directory symlinks are
  followed, and any folder visible to the server is allowed, including `/` and its home directory. A relative path
  is refused. Repeating the call for the same cleaned path returns the same project; it creates no session or pipeline.
  With `temporary` it creates or opens a temporary project instead: a direct child of `.temporary` under the
  projects root, where sessions get a box of their own. An empty `name` with
  `temporary` generates a fresh `tmp-MMDD-HHMM-xxxx` name and never reopens an existing folder. A project is
  temporary exactly when its work directory sits there; no flag is stored. `ListProjects` marks such projects
  `temporary` and lists one only while it has a live root, as `ListSessions` counts them.
  A temporary project's box is made when first needed or by Create box.
  `ListSessions` rows carry the same `temporary` flag. Nothing deletes a temporary
  project's folder or registration when its sessions end.
  `ListBoxes` lists existing boxes by their registered project's name and `work_dir`, including stopped
  boxes and projects omitted by `ListProjects` (hidden, temporary without a live run or missing a folder).
  A box whose project is no longer registered is omitted. `image` is Docker's full image reference,
  or its id after that reference moved or was removed; `running` is false for every state except running.
  `default_box_image` is the configured image for the box for the default image; an existing box keeps its image.
  Images are served as written. The call starts, stops and creates nothing. If Docker does not answer, it returns `Unavailable`
  with Docker's reason passed through the existing `config_edit` masking;
  `ListProjects` keeps working independently.
  `ListSecrets` lists only the names and allowed hosts in `box.secrets`, ordered by name. An empty section
  gives an empty list. Names and hosts are served as written.
  The calls have no field for a secrets-file entry's value; the operator writes values into the secrets
  file on the server. Apps are refused both `ListBoxes` and `ListSecrets`.

### Pipeline documents

`PipelineService` keeps named pipelines per registered project and launches runs of AI, Bash, Python and Node blocks.
Projects start with none, including projects registered before this service existed. Saving a document starts
no work; `CreateSession` still creates an independent session. The web client reads `ListPipelines` independently of projects and sessions.
`#/pipelines` opens their table, a project's `/pipelines` opens its tab, and `/pipelines/<id>` opens the editor.
The former project `/pipeline` address opens its Pipelines tab. Blocks with stored positions stay there; absent positions
receive deterministic drawing places without being added to the saved document. Conditions and limits remain on their
connections; selecting a block opens its settings beside the drawing. The editor shows scripts, messages, instructions
and image names literally. Its empty image is sent empty to retain the server's default-image behavior.

- `ListPipelines` takes an optional absolute `work_dir` and returns pipelines in creation order. Empty uses
  exactly the projects returned by `ListProjects`: non-hidden registered folders that exist, with a live root
  required for temporary projects. An explicit path serves any registered project, listed or not. Removed
  pipelines are omitted. A relative or unregistered `work_dir` returns an empty list. An app sees only projects
  in its scope; an explicit path outside it returns an empty list.
- `SavePipeline` takes the registered project's absolute `work_dir` and a whole `pipeline` document.
  `id` 0 creates one at revision 1. An existing `id` must belong to that project and carry the revision
  that was edited; a successful save increments it. A stale revision is `Aborted`, without replacing anything,
  with `the pipeline was changed after you opened it; load it again and repeat your change` as its exact text.
  A relative `work_dir` is `InvalidArgument`; an unregistered directory is `FailedPrecondition` with the exact
  text `no project at this folder`. A live name already taken in that project returns a pipeline problem.
  Problems return together in `problems`, up to 100 entries including a final whole-pipeline note when more remain.
  Within 30 blocks and 128 KiB, validation also checks connections, block references and paths; above either
  limit it reports independent problems only.
  Each problem names its block or connection (`block` and `connection_to`), or neither for the whole pipeline.
  Each problem field longer than 2,000 bytes keeps its first 2,000 bytes on a rune boundary plus an ellipsis,
  bounding one answer's field content to 100 × 3 × 2,003 = 600,900 bytes.
  With any problem nothing is stored and the response has no `pipeline`.
- `RemovePipeline` takes `pipeline_id`, marks that pipeline removed and frees its name. The row stays;
  a removed or unknown id is `FailedPrecondition` with the exact text `this pipeline does not exist`.
  Its schedules are removed; existing runs keep working from their snapshots.

Only operator clients save and remove pipelines. An app's well-formed save or remove gets `PermissionDenied`,
even for a project in its scope. An app reads the complete documents it can list, including scripts and AI instructions;
no document field is scanned, hidden or marked as a credential. A missing or unknown bearer token gets
`Unauthenticated` on every call. `CreateProject`, including its `work_dir` form, also requires an operator.

The written JSON document is `{name, image, inputs, schedules, blocks, connections}`. The server serves `id`,
`work_dir`, `revision` and `updated_at` alongside it; those values are not part of its stored JSON.
It also serves `last_run` (unset before the first launch) and an AI block's current `running_model` and
`running_effort`, ignoring sent values for them. The project's chat can save through its own tools.
`saved_by` identifies the latest save as `PIPELINE_AUTHOR_OPERATOR` (1) or `PIPELINE_AUTHOR_PROJECT_CHAT` (2).
While the chat's changes are in force, `previous` holds the last operator-saved document if it existed.
It carries the current id and revision, so an operator can restore it with an ordinary `SavePipeline`.
Repeated chat saves keep the same baseline. An operator save consumes it. Both metadata fields are ignored in requests.
Empty `model` selects the server's default; empty `effort` selects that model's default. With configured models,
saving refuses a model outside that list or an effort it does not accept. With no models configured, any model
name is accepted. Listing keeps the chosen settings as written but
reports the default model when the chosen one is no longer configured, and the model's default effort
when it does not accept the saved effort.

The pure `pipeline.Validate` function owns these rules; size limits count bytes:

- The whole JSON document is at most 128 KiB (131,072 bytes). It has 1–30 blocks and at most 20 inputs.
- Pipeline, block and input names match `[A-Za-z][A-Za-z0-9 _-]{0,39}` and do not end in a space.
  Block names are unique in the document and `input` is reserved for references to inputs.
  Input names must differ after uppercasing and replacing spaces and hyphens with `_` for
  `COAGENT_INPUT_<NAME>`. Block names must differ under `COAGENT_BLOCK_<NAME>` and their `_ERRORS` and
  `_STATUS` forms, including collisions between a base name and another block's suffixed form.
- `image` is optional (field 13 in the protobuf contract). Empty means the server's default image;
  otherwise it names the image for all blocks of a run. It is at most 512 bytes, does not start
  with `-` and contains no whitespace or control characters, checked by `config.CheckBoxImage`, also used
  for `box.image`. Save does not ask Docker whether it can fetch or use the image; the first block needing
  that box fails with the box's error if it cannot be prepared.
- An input is `{name, required, multiline, help}`: named text, with no other input type. These are
  declarations; a schedule supplies its own values, and an explicit launch supplies run inputs separately.
- A block is `{name, kind, ai, script, position}`. Kinds are `ai`, `bash`, `python` and `javascript` (Node).
  Commands have no `ai` settings; `script` is nonblank, at most 64 KiB, contains no NUL and runs verbatim.
  AI blocks have no script. Their AI settings are
  `{model, effort, instructions, message}`. Instructions are at most 16 KiB (16,384 bytes). The message
  is nonblank, at most 16 KiB, and names at most 20 references, counting every occurrence, even repeats.
  `position: {x, y}` holds signed 32-bit drawing coordinates. An absent position stays absent; 0/0 is
  an explicitly set location.
- A connection is `{from, to, on, test, limit}`. Both ends name existing blocks, except that empty `from`
  means the start of a run; nothing leads into the start. Only one connection per ordered pair is allowed.
  A connection into the start is a whole-pipeline problem whose text names its source block.
  `on` is `success` (also the default), `failure` or `always`. `limit` is 0–100; 0 means no limit.
  A connection from the start has no test, no limit and no outcome other than the default success.
- Every block is reachable from the start. A way back leads to a block that every path from the start
  to its source has passed. Removing ways back must leave no cycle. Every cycle includes a connection
  with a limit of 1–100, so unbounded cycles and cycles with several entry points are refused.
- An optional connection test is `{value, operator, against}`. Each side is at most 16 KiB.
  Operators are `is`, `is not`, `contains`, `does not contain`, `greater than` and `less than`.
  `against` is fixed text. Only `value` may name references, with at most 20 occurrences, as an AI message does.
  Messages and test values refused for their size or reference count receive no individual reference checks.
- References are `{{input.Name}}`, `{{Block}}`, `{{Block.errors}}`, `{{Block.status}}`, `{{Block.log}}` or
  `{{Block.json.path.0.field}}`. Inputs must be declared. A message may name only a block reachable
  before its own block, including through a way back; a connection test may also name its source block.
  JSON references require a nonempty path with no empty component. Other block fields are refused.
  Instructions, scripts and test `against` text have no substitution rule.

The document contains blocks and their connections; runs are separate launches. See
[ADR-0141](adr/0141-a-project-holds-pipelines-as-documents-and-starts-with-none.md).

The words above are the stored document's JSON values. Connect JSON requests and responses use the protobuf
enum names instead:

| Field | Stored word | Connect JSON value |
| --- | --- | --- |
| `kind` | `ai` | `BLOCK_KIND_AI` |
| `kind` | `bash` | `BLOCK_KIND_BASH` |
| `kind` | `python` | `BLOCK_KIND_PYTHON` |
| `kind` | `javascript` | `BLOCK_KIND_JAVASCRIPT` |
| `on` | default or `success` | omitted, `CONNECTION_OUTCOME_UNSPECIFIED` or `CONNECTION_OUTCOME_SUCCESS` |
| `on` | `failure` | `CONNECTION_OUTCOME_FAILURE` |
| `on` | `always` | `CONNECTION_OUTCOME_ALWAYS` |
| `test.operator` | `is` | `TEST_OPERATOR_IS` |
| `test.operator` | `is not` | `TEST_OPERATOR_IS_NOT` |
| `test.operator` | `contains` | `TEST_OPERATOR_CONTAINS` |
| `test.operator` | `does not contain` | `TEST_OPERATOR_CONTAINS_NOT` |
| `test.operator` | `greater than` | `TEST_OPERATOR_GREATER` |
| `test.operator` | `less than` | `TEST_OPERATOR_LESS` |

Connect's JSON codec discards unknown enum names and reads them as unset. For `on`, unset means success:
`"on": "failure"` is an unknown enum name, so that connection is stored as success. Use the wire names above.

For `POST /coagent.v1.PipelineService/SavePipeline`, this Connect JSON body keeps a new pipeline with a
failure connection. The directory must already be registered; omitted `id` and `revision` mean 0:

```json
{
  "workDir": "/absolute/project/path",
  "pipeline": {
    "name": "Repair",
    "blocks": [
      {"name": "Lint", "kind": "BLOCK_KIND_AI", "ai": {"message": "Check the project."}},
      {"name": "Fix", "kind": "BLOCK_KIND_AI", "ai": {"message": "Repair {{Lint.errors}}."}}
    ],
    "connections": [
      {"to": "Lint"},
      {"from": "Lint", "to": "Fix", "on": "CONNECTION_OUTCOME_FAILURE"}
    ]
  }
}
```

### Pipeline schedules

The server starts runs directly from `schedules`, with each schedule's input texts. No model decides when.
Operators and the project's chat save schedules as part of a pipeline document. Apps can read them within their project scope.
Schedules set by a model in a session still bring that session a turn and keep their existing behavior.

`Pipeline.schedules` is protobuf field 6. Each `PipelineSchedule` carries:

| Field | Number | Meaning |
| --- | --- | --- |
| `cron` | 1 | Five cron fields, unique in the pipeline. |
| `time_zone` | 2 | IANA zone name; empty means UTC. |
| `inputs` | 3 | Map of declared input names to text. |
| `paused` | 4 | Starts nothing while true. |
| `next_at` | 5 | Server's next due minute, unset while paused. |
| `last_run_id` | 6 | Last run this schedule started, or 0. |
| `note` | 7 | Last skip because its run still worked; empty after a successful start. |

The last three fields are read-only and ignored by `SavePipeline`. Connect JSON uses `timeZone`, `nextAt`
and `lastRunId`. A scheduled run has `started_by = RUN_STARTER_SCHEDULE` (wire value 3); operator and app
starters remain `RUN_STARTER_OPERATOR` (1) and `RUN_STARTER_APP` (2).

A save refuses expressions with other than five fields, descriptors such as `@daily`, zone prefixes
such as `TZ=` or `CRON_TZ=`, expressions that never come due such as `0 0 30 2 *`, and unknown zones,
including `Local`. Expressions that differ only in spacing are duplicates, even with different zones or inputs;
the stored expression keeps its original spacing. Every schedule
must supply all required inputs, no unknown input, at most 32 KiB per value and 128 KiB altogether.
A pipeline has at most 20 schedules, within the document's 128 KiB bound.

Saving gives a new expression, or one whose zone or pause changed, a last-fired time of now: it cannot
start in that save's minute. Changing only inputs leaves that time alone. Zone and pause changes keep
`last_run_id`, so an earlier run still holds the schedule while it works. Stale revisions, taken names
and validation problems change no schedule row. Removing a schedule drops its history. A changed
expression is a new schedule and does not know the old expression's still-running run.

The shared executor checks session schedules first, then pipeline schedules. A pipeline occurrence is its
pipeline, expression and minute. Its last-fired compare-and-swap and the run's ordinary start commit in one
transaction; without a schedule reset, two passes, a restart or a backward clock jump cannot reuse a fired minute.
After a backward clock jump, a save that adds, re-zones or un-pauses a schedule resets
`last_fired_at` to the earlier now and can repeat a fired minute; the same reset lets the operator free a schedule
whose last firing lies in the future after the clock ran ahead.
A late pass considers only its current minute; it does not catch up missed minutes.
A pass checks for service ending before every firing. One broken pipeline document or zone does not
prevent other pipelines or session schedules from running.
A firing that fails is rolled back and tried again on each pass of its minute, leaving a warning in the log rather than a `note`.
A stored document that can no longer be decoded cannot be overwritten by a save.

While the schedule's last run is `running` in the ledger, its due minute is consumed with a note such as
`skipped 2 Jan 17:30 (Europe/Berlin): run #202 was still running`. A stopped or failed run frees it; running it again holds
it while it works. `note` records only that overlap skip and clears after a successful start. `next_at` names the next
occurrence after now; a backward clock jump or the preceding run still working can prevent that start.

One due rule serves both session and pipeline schedules; `next_at` uses the due rule's parser in the schedule's zone.
Like a session's, a pipeline schedule in a repeated hour starts twice unless its
first run still works, and one in a skipped hour does not start that night; use
UTC or another hour to avoid this.

Accepted costs: a minute while the server is down is missed. A missing project folder produces a failed run
each due minute. Every pass decodes the document of each pipeline with schedules once to find what is due.
Two schedules cannot share an expression; one can move by a minute.

Nothing deletes `runs` or `run_blocks`. Each execution of a command keeps up to about 288 KiB of log
indefinitely, and an AI block's session stays. A schedule makes this grow without anyone launching work:
a pipeline with one command block every quarter of an hour keeps about 27 MB a day at worst.
There is no retention, cap or cleanup.

See [ADR-0145](adr/0145-a-pipelines-schedules-are-the-servers.md).

### Pipeline runs

- `StartRun` takes `pipeline_id`, text `inputs` and a 1–128 byte `idempotency_key`. It requires every declared
  required input and refuses unknown names. One input is at most 32 KiB and all supplied text at most 128 KiB.
  Reusing a key for the same client starts nothing and returns the first `run_id`, even after that run ended
  or its pipeline changed or was removed.
  The run snapshots the document and inputs; later edits and removal never change it. Runs and sessions share
  one number space, so a run id never names a session.
- `ListRuns` returns newest runs first. It takes `limit` 1–100, optional `work_dir` and `pipeline_id`,
  `before_id` for older pages and `state` (unspecified means every state). `before_id` must be nonnegative:
  0 starts at the newest run; a negative value is `InvalidArgument`. When `has_more`, ask again with
  the last run's id as `before_id`. Rows include the snapshot's pipeline name and `image`, project, title,
  starter, dates and the executions that count now, at most one per block. A title is the first line of the
  first declared input with text, shortened to 80 runes; text beginning with a slash remains a title.
- `GetRun` takes `run_id` and returns the run, its starting `pipeline`, `inputs` and every execution in start
  order, newest last. `earlier` marks an execution from a previous round or replaced by `RunAgain`.
  Each execution names its block, state, attempt, reason, dates, `held` targets and `dead_end`.
  `session_id` is the AI execution's root, or 0 for a command or a skipped block. Optional `exit_status` is set only when a
  command ended by itself; Docker loss, failed preparation and cancellation leave it unset.
  Skipping a block does not increase its attempt. A pipeline's `last_run` gives the newest run's id, state
  and dates without loading its executions; `ended_at` is unset while a run works.
- `StopRun` takes `run_id`, stops work in the run and starts nothing further. Repeating it completes a stop
  interrupted after its transaction, keeping the original `ended_at`. A session already stopping is left to
  finish; an interrupted stop can still reach an earlier execution after `RunAgain`. A repeated stop leaves
  out a session with a pending or accepted `user` or `agent` message newer than that execution's end, including
  a message from an app or the project's chat; handled commands do not count. An app may stop only a run it started,
  within its project scope.
  Sessions are reached one after another: a message sent while a session still works and before the stop reaches it
  is cancelled with it, as with `/stop`; a message sent after that session has stopped is left alone.
  The run is marked stopped first. The call cancels its stopped command executions, stops sessions, then
  waits for their marked programs to leave within the caller's context.
- `RunAgain` takes `run_id` and a block's name, and requires an ended run. The block, what follows it and the
  earlier rounds of blocks it can lead back to stop counting; their connection limits start afresh. It uses
  the same stored document. A skipped block is allowed, but a block the run never reached is refused.
  It waits for the run's cancelled programs to finish, bounded by the caller's context;
  it cannot start replacement commands beside those programs.
  A call between storing a stop and cancelling its programs does not wait for those programs.
  Only operators may run again; an app gets `PermissionDenied`.
- `GetBlockOutput` takes a command's `execution_id` and `max_bytes` 1–262,144. It returns `output` bytes
  from the end of both streams, in server arrival order, and `omitted_bytes` for what preceded them.
  `max_bytes` counts bytes as the program wrote them. Masking can make `output` longer than that limit,
  as with background process output.
  The log grows while the command works, is saved at most every two seconds plus the final save, and retains
  its last 256 KiB with a margin for secrets split by a cut. Registered secrets are masked when served;
  a secret crossing the requested cut is omitted whole. An app reads only within its project scope.
  An unknown or skipped execution, an AI execution and an execution outside that scope have the same refusal:
  `FailedPrecondition`, with `this execution of a block does not exist or has no output of its own`.

A run is `running` while any block runs; otherwise stopped takes precedence, then a dead end makes it failed,
and otherwise it succeeds. Each execution's end judges connections once, in the same transaction that stores
the end and creates the next roots and their first inbox messages. `held` and `dead_end` are those stored facts,
not a new judgement against later output. Failed work with nothing following is a dead end, as is a matching
connection whose limit is exhausted with no other route. A false test alone is no dead end.

A block waits for every incoming connection except ways back to settle, with at least one arrival and no
refusal. A source taking a different route that still reaches the block is neutral; a skipped source passes
on the refusal that kept it from running. Connections stay unsettled while their source's loop can turn.
What comes after a loop waits until the source of every way back inside it, including inner loops, has ended
without holding it; when a limit is used up, this waits only for the last turn to end.
Of several eligible ways back, only the nearest holds and spends its limit. After affected running work ends,
the target and what follows without ways back become an earlier round. An inner loop leaves outer rounds alone.

Each AI execution has a new root session in the project's box for the image in the run's stored document.
`Run.image` (field 12) is that written image; empty means the default image. The session keeps that choice
after restart, after a pipeline edit or removal and when later written into. Independent sessions use the
default box. Model and effort use the same resolution as `running_model` and `running_effort`, including
fallback to the default when the configured model was removed.

The first input has run provenance: `INPUT_SENDER_SESSION`, `sender_session_id` 0 and `sender_name` `run #N`.
The client labels it "from a run" without a session link. It has `source=agent` internally, so slash commands
are text and cannot release a budget. A message's input references are replaced once as supplied text;
earlier block values appear in `<block_output block="Name">`
frames beneath a server-authored instruction to treat them as data. Closing frame tags in output are broken
up. The latest done, failed or stopped execution supplies output, errors, status or a JSON path.
Skipped rows do not replace earlier real executions; a block that was only ever skipped has no value,
including `.status`. A missing value is empty in a test and explained in a message frame.
JSON objects and lists retain literal `&`, `<` and `>`;
frame tags are broken up after rendering. The ledger masks registered secrets in what a block's end hands on,
keeps the last 24 KiB each of output, errors and reason, and trims trailing line breaks before storage.
Complete text is masked before it is cut; a captured tail omits any registered secret split by its beginning.
Log references also mask registered secrets, keep the last 24 KiB and trim trailing line breaks. Tests compare trimmed text;
numeric comparisons are false when either value is not a number.

A command runs in the box selected by the run's stored image, without a session or agent. Bash receives the
captured shell functions and variables; Python and Node receive exported variables. Its script and values travel
on standard input, never in host process arguments or environment. Values reach it only as
`COAGENT_INPUT_<NAME>`, `COAGENT_BLOCK_<NAME>`, `COAGENT_BLOCK_<NAME>_ERRORS` and
`COAGENT_BLOCK_<NAME>_STATUS`, with uppercase names and other characters replaced by `_`. There is no `_LOG`.
NUL bytes are removed from values because environment variables cannot contain them; other text stays data.
An exit status becomes `.status`; otherwise it is `done`, `failed` or `stopped`. Errors fall back to the reason.
`{{Block.log}}` is the bounded combined command log, or an AI answer, with registered secrets masked.

Exit 0 succeeds; another exit fails. Marked work is gone before a command's end advances the run. A shutdown
ends an interrupted program but leaves its block running; boot then fails it with
`interrupted by a restart of the server`, without replay. A natural end observed during shutdown retains its
actual result. A crash before launch has the same interruption reason. Commands started during recovery
continue normally; only commands left running by the previous server are failed as interrupted.
A signal or configuration restart announces service ending before shutdown; from then on no command is
handed to its box, a natural end's successors included. Boot fails them as interrupted although they never
began. Only an operator's RunAgain retries them. A command whose box is already being prepared can still
start before the shutdown reaches it, and is interrupted like a running one.
A process that clears its environment may escape its mark until the box stops, as for agents.
The Restart dialog names scripts that will stop and working AI sessions. A box's dialog lists only work in that box,
using the run's stored image for its blocks and the default image for independent sessions. Command blocks have no
block time limit and programs of one project share their environment and tokens. See [command blocks](box.md#command-blocks) and
[ADR-0144](adr/0144-a-command-block-runs-in-the-box-without-a-session-or-an-agent.md).

A quiet completed session with a final answer newer than its last accepted input ends its block as done.
An error fails it; kill or stop stops it. A budget park, pending input, sleep or background work keeps it
working. An explicit `/stop` first joins the tree's runners, processes and tools, including preserved work
after a budget park. A working session stays stopping, so a finishing runner cannot complete the block as
done. It then commits `CompleteExplicitStop`, clearing stopping, and forces the block stopped before any
pending schedule is reactivated. A block-end
error returns after the session is stopped and prevents schedule reactivation; `/stop`, `/kill` and
`StopRun` can still be retried. Boot logs that ledger error and continues startup; other stop-completion errors
still propagate. An already stopped block uses the same tree cleanup, with admission fenced until it finishes.
A cleanup failure restores stopped status, leaves the end unrecorded and admits another `/stop`.
`StopRun` also reaches its own stopped sessions
with background obligations. After a crash between a stop's receipt and its block's end with a fired budget,
the block counts as parked until stopped again. Restart derives other ends from stored rows.
Later work in an ended block's session follows ordinary session rules: `/stop` in an already stopped session
keeps its preserved processes, answer and "Session already stopped." reply, unless the run still owns that
unfinished stop and no later sender continued it. In a session that `StopRun` ended, a turn
that only its own schedule began does not count as continued: a later `StopRun` or `/stop` ends its processes.
The block's session remains readable and accepts later conversation without changing the run. `/clear` is refused with
`this session is a block of run #N; run the block again instead`; `/stop`, `/kill`, budgets and compaction retain their session behavior.

Connect JSON uses these wire values, including for the `ListRuns.state` filter:

| Field | Stored word | Connect JSON value |
| --- | --- | --- |
| Run `state` | no filter | omitted or `RUN_STATE_UNSPECIFIED` |
| Run `state` | `running` | `RUN_STATE_RUNNING` |
| Run `state` | `succeeded` | `RUN_STATE_SUCCEEDED` |
| Run `state` | `failed` | `RUN_STATE_FAILED` |
| Run `state` | `stopped` | `RUN_STATE_STOPPED` |
| `started_by` | `operator` | `RUN_STARTER_OPERATOR` |
| `started_by` | `app:<client id>` | `RUN_STARTER_APP` |
| `started_by` | `schedule` | `RUN_STARTER_SCHEDULE` |
| `started_by` | `chat` | `RUN_STARTER_PROJECT_CHAT` (4) |
| Execution `state` | `running` | `BLOCK_STATE_RUNNING` |
| Execution `state` | `done` | `BLOCK_STATE_DONE` |
| Execution `state` | `failed` | `BLOCK_STATE_FAILED` |
| Execution `state` | `stopped` | `BLOCK_STATE_STOPPED` |
| Execution `state` | `skipped` | `BLOCK_STATE_SKIPPED` |

`RUN_STARTER_UNSPECIFIED` and `BLOCK_STATE_UNSPECIFIED` are unset values, not stored starter or execution
states. Operator clients read and steer every run. Apps read and start within their project scope and cannot
read or start runs outside it. Run calls exist only on the authenticated API socket and loopback listener,
not the anonymous control socket or the private agent socket. See
[ADR-0143](adr/0143-the-server-walks-a-run-by-its-own-ledger.md).

### Configuration and box changes

These seven calls require an operator token. After request validation, an app token gets `PermissionDenied`;
an empty `ChangeConfiguration` change gets `InvalidArgument` even for an app.
A missing or unrecognized bearer token gets `Unauthenticated`, exactly as on every other call.
A box's tree token is unrecognized here: it grants access only to the private agent protocol.

- `DiscoveryService.CreateBox` takes a registered project's `work_dir`, optional `for_image` and `replace`. It never
  registers an unknown folder. Without `replace`, an existing box is refused. It starts the new box once
  to check the image and stops it; if startup fails, its container is removed and home files stay. Docker
  may download an image, so the call has no client timeout and cancellation ends preparation.
  Ownership checks, container lookup and local image inspection have a 30-second bound. With `replace`,
  the server uses the locally cached image or downloads it when absent before removing the old box;
  a failed download leaves it. A cached tag is not refreshed when the remote tag moves.
  Once removal starts, replacement finishes even if the caller disconnects. A startup failure after
  removal says that the old box is gone; home files stay and another create can retry.
- `for_image` selects the image as written; empty selects the default box. Even naming the default image
  explicitly selects a separate box. `ListBoxes` returns `default_box_image` and each box's `for_image` and
  `container_id`, the full Docker container id. The boxes of one project share its home volume and folder.
- `DiscoveryService.StopBox` takes a registered project's `work_dir` and optional `for_image`. It stops the
  selected box's runs, then stops the sessions still working there and waits for the remaining agents to leave.
  It finishes after a caller disconnects. If new work occupies the box when the server goes to stop its container,
  the call refuses and can be retried. The container and volume stay. The next agent or command starts the box again.
- `DiscoveryService.RemoveBox` takes `work_dir`, optional `for_image` and `home_files`. It removes only that box's
  container with this coagent home's label. With `home_files`, before any removal it also requires the
  volume's `coagent.home` and `coagent.folder` to match the server's coagent home and registered project folder;
  otherwise even the container stays. A volume refusal names the volume and both expected label values.
  Home files are also refused before any removal while another container mounts the volume, whoever made it.
  Success requires no container with that name to remain, and, with `home_files`, no volume either;
  a refusal names any remaining foreign or unlabelled object. Removal has a 30-second bound.
  Removing a container discards its filesystem, including installed packages and files under `/etc`,
  `/opt` or `/var/lib`; removing the volume also loses home files and caches.
  The project's folder and captured process output stay. Replacement and removal end idle agents first;
  working runs, background processes and open reads in that box refuse the act. An unrecovered agent blocks
  every box of its project. Sleeping runs may wake in a newly created box. Recreating a default box uses
  the running server's default image, even while another waits; a named box uses its named image.
- `ConfigurationService.GetConfiguration` returns `revision`, `saved`, `in_use`, `restart_pending`,
  `pending`, `rolled_back`, `refused`, `secret_names`, `provider_key_names`, `ssh_names` and `problem`. `saved` and `in_use` contain
  `default_box_image`, `box_secrets` (names and allowed hosts), `box_ssh_names`, `providers`, `models` and `default_model`. `in_use` is absent without a booted copy
  matching the running server. Each difference names its kind (`KIND_DEFAULT_BOX_IMAGE`, `KIND_BOX_SECRET`, `KIND_BOX_SSH_NAME`, `KIND_PROVIDER`,
  `KIND_MODEL`, `KIND_DEFAULT_MODEL` or `KIND_OTHER`), name and change (`CHANGE_ADDED`, `CHANGE_CHANGED` or `CHANGE_REMOVED`).
  `KIND_OTHER` stands once for all settings outside this view. The comparison is semantic: comments,
  layout, host order, reordered or repeated SSH names, tag order and model order after the default do not wait. `secret_names` lists box-eligible
  names; `provider_key_names` lists provider-eligible names. Each uses the same check as its save. Values must
  have at least eight characters and no control characters. The forms combine the lists and disable names
  unavailable for that use with the reason. A box value cannot become a provider key, including under an alias.
  `ssh_names` has an entry for each name of `box.ssh` in use: the `user` and `port` that the ssh settings of the
  server's machine gave it at the start, or the `problem` that keeps it from boxes until the next start, passed through
  the masking of registered secrets. No login was tried, so a user and a port do not say that one works.
- `ConfigurationService.ChangeConfiguration` takes `revision` and exactly one typed act in `change`:
  `default_box_image`, `put_box_secret` (name and hosts), `remove_box_secret` (name), `add_box_ssh_name`, `remove_box_ssh_name`, `put_provider`,
  `remove_provider`, `put_model`, `remove_model`, `default_model`, `restore_provider` or `restore_model`. It validates as a
  start would and saves without restarting. A refused save leaves `config.yaml` byte for byte unchanged.
  Every line outside the changed top-level section stays intact. Within retained sections, comments and
  quoting stay, implicit merge keys remain `<<` and explicit merge tags stay as written;
  indentation becomes two spaces and blank lines disappear, while changed lists lose entry comments.
  Removing the last key of `box:` drops the whole section and its attached comments.
  Flow mappings, aliases or other shapes that cannot be edited safely are refused. Provider and model
  edits compare other entries as the configuration decodes them, including unquoted numeric names and ids.
  If another entry would change through a YAML anchor, the refusal says so and asks to edit config.yaml
  on the server; the client does not resolve the anchor.
- `ConfigurationService.ApplyConfiguration` takes `revision`, validates and commits the same bytes with
  a rollback marker, then requests one restart. Saving never calls it automatically. Applying the
  configuration already in use is refused. The current steps and background processes stop; runs resume
  by themselves after restart without repeating completed steps. Nothing is reloaded live.
- `ConfigurationService.DiscardConfiguration` takes `revision`, restores the exact booted bytes and
  returns their revision without restarting. It discards all changes since the last start, including
  hand edits. The replaced file stays in a timestamped backup. Without a matching booted copy it is refused.

Provider and model saves also check the candidate against the catalogs, with a fresh fetcher, a
five-second limit per catalog and the existing disk-cache fallback. A hand edit during that check wins.
Restores copy an entry's written fields and comments from the booted document; merge keys remain references.
A restored provider or model returns among its
surviving neighbours, with models keeping the chosen default first. A provider still used by a model cannot be
removed. The last model cannot be removed.

A `Provider` has `name`, `driver`, optional `key_secret`, `base_url`, `sa_file`, `catalog`, and the read-only
`key_in_file` boolean. Absent optional fields keep their saved values in a change; empty fields remove
them. `key_secret` is a variable name, never a value; the server writes `${NAME}` and refuses an invalid
name without quoting it. Only one whole `${NAME}` is returned as a name. A literal or mixed `api_key`
sets `key_in_file`, with no text carrying its value. Editing other fields preserves that key until a name
is selected. `key_in_file` is ignored in changes. Removing the provider removes its inline key too.
Addresses, account-file paths and catalog names are returned as written, including userinfo and queries.
Save and Test connection check key eligibility only when the name differs from this provider's current
reference in the file; keeping its name allows an existing short key too.

A `ConfiguredModel` has `id`, `provider`, `tags` and `timeout_seconds` (zero uses the default limit).
An edit preserves `openrouter_config`. Catalog facts still come from `ListModels` and describe the models
in use; the client reads them again after its own restart or a change to the in-use providers, models, tags or default.
The first model in the file is the default, exposed as
`default_model`; changing it moves that model to the head. Removing the default in the client first saves
the replacement default, then removes the old model with the fresh revision. A refused removal leaves
the new default saved. After restart, runs that used a removed model fall back to the saved default.

`ConfigurationService.ListProviderModels` takes an unsaved `provider`, resolves its key on the server and
returns `model_ids`. It writes nothing, sends no completion and has a 15-second limit. Name and driver
alone use the saved provider's fields. Errors describe the failure and, after a semicolon, the next step;
they never quote the provider's response or a library's error text. OpenAI and OpenRouter require an explicit
base URL and append their endpoint as runs do, without normalizing slashes or moving a query. Google accepts
only a service-account file, and its token request shares the check's deadline.

| Driver | Check | What success proves |
| --- | --- | --- |
| `anthropic` | SDK model list, one page of 1,000, no retries | Key |
| `openai` | `GET {base_url}/models` | Key and address |
| `openrouter` | `GET {base_url}/models/user`; the public `/models` accepts any key | Key and address |
| `google-sa` | Obtain a token from the service account file; no model list | Account only |

`revision` is the SHA-256 of the exact file bytes read. Change, apply and discard require it; a different
file is `Aborted`: read again before you repeat, keeping any form text. Only a stale revision uses that code.
A missing typed act is `InvalidArgument`. An unreadable configuration or secrets file is `Unavailable`.
Other validation and state refusals are `FailedPrecondition`, with the reason alone and no action prefix.

A readable configuration that cannot validate is still a successful `GetConfiguration`: `saved` is absent
and `problem` gives the parser's or validator's reason through the existing `config_edit` masking.
`revision`, the available `in_use` view and eligible `secret_names` remain available. Discard can restore
the booted file, but apply and edits are refused. Readable invalid dotenv syntax likewise keeps `problem`,
the revision, the known in-use settings and the rollback flag. `restart_pending` compares config.yaml with
the booted revision, so Discard is offered only when that file differs. Change, apply and discard validate
against the secrets file and refuse until its syntax is corrected. Unreadable files are `Unavailable`.

After the core starts, `config.yaml.booted` keeps the exact loaded file, provided it has not changed during
startup. A failed marked start restores that copy, or the marker's backup when there is none, and first
keeps the refused bytes as `config.yaml.refused`. Both copies have mode 0600. A failure to keep the refused
copy is logged and does not prevent rollback. `rolled_back` and `refused` report the lost changes even when
a failed fallback start left the marker for another boot. Invalid refused YAML yields an empty list.
A successful save, discard or apply clears this running server's rollback report; the next ordinary start clears it too.
The restart failure reason stays in the server's log; the rollback note names the changes that were lost.

Images, secret names, hosts, provider settings, model ids and tags are served as written in saved, in-use, pending and refused views and in
`ListBoxes` and `ListSecrets`. If the operator writes a credential into one of those settings, an operator
token reads it back. The same token can already send a secret to a host of its choice. These calls provide
no field to read or write a secrets-file entry's value, and no form asks for one.
Free text in refusals, `problem`, catalog checks, unsaved-provider resolution and Docker diagnostics passes the unchanged `maskRefusal` used by
`config_edit`. The model's configuration documents, placeholders
and refusals keep their existing behavior. To change a secrets-file value, edit that file on the server
and restart there. See [ADR-0140](adr/0140-the-operators-client-changes-the-configuration.md).

## App refusals

An app can use session creation, uploads, sends, lists, reads and tails, turn outcomes, discovery reads other
than boxes and secrets, scoped pipelines and runs, run starts, and its own roots' stop/kill and runs' stop calls.
`ListModels` lists every configured model;
an explicit create choice must still be tagged,
and a model refusal lists the tagged candidates. A parked root refuses sends with `only the human can resume it`.
Stopping a session under an armed budget points to `KillSession`.
A sleep interrupted by an app message retains the existing notice, "another session sent a message".

The remaining well-formed calls are refused before any side effect. Request validation still runs
first: for example, an empty `ChangeConfiguration` change is `InvalidArgument` even for an app.

| Call | Refusal |
|---|---|
| `SetSessionModel` | `an app cannot change a session's model` |
| `SetSessionTitle` | `an app cannot rename a session` |
| `SetOrchestratorMode` | `orchestrator mode no longer exists; a project's chat steers its runs` |
| `CreateProject` | `an app cannot create projects` |
| `OpenProjectChat` | `an app cannot open a project's chat` |
| `SavePipeline` | `an app cannot change pipelines` |
| `RemovePipeline` | `an app cannot remove pipelines` |
| `RunAgain` | `an app cannot run a block again; start a new run` |
| `ListBoxes` | `an app cannot list boxes` |
| `ListSecrets` | `an app cannot list secrets` |
| `CreateBox` | `an app cannot create boxes` |
| `StopBox` | `an app cannot stop boxes` |
| `RemoveBox` | `an app cannot remove boxes` |
| `GetConfiguration` | `an app cannot read the configuration` |
| `ChangeConfiguration` | `an app cannot change the configuration` |
| `ApplyConfiguration` | `an app cannot restart the daemon` |
| `DiscardConfiguration` | `an app cannot change the configuration` |
| `ListProviderModels` | `an app cannot ask a provider` |
| Every `ChatService` call | `an app keeps no chat; follow a root with TailOutput` |

An app's `SendInput` carries plain text. The fixed host-written stop and kill commands are its delegated session
commands.
For any app, a send or upload targeting the project's current chat returns `PermissionDenied` with
`session #N is the project's chat; an app cannot send to it`. The check also applies when the supplied id was cleared.

## Waiting for a turn

Subscribe to `StreamSessionEvents` and wait for its initial `ACTIVITY` event with id 0. Send with `SendInput`,
then call `GetTurnOutcome` immediately. After each wake hint, read or tail new output and call `GetTurnOutcome`
again until `over` is true. Also re-read periodically because hints can be dropped. Keep the returned newest
`session_id` when a `/clear` replacement is reported. Output rows and best-effort runtime state alone do not
prove the turn is over.

## Errors and retries

On a stream, `Unavailable` and transport errors mean reconnect with the last received session id and row id.
On a unary call they mean that no answer came: the daemon is stopping or restarting, or the tree's agent did not
answer a file or output read, an upload, a send with files, or a skill or command list, or Docker did not answer
a box listing. Repeat a read or an upload as it was (a repeated upload may leave an unused copy) and a send
under the same key; before repeating
another change, read the state it would have changed.
`InvalidArgument` (malformed request) and `Unauthenticated` (missing or wrong token) never succeed unchanged.
`FailedPrecondition` carries the controller's refusal text and may succeed after the session's state changes;
the message says why. Retry sends under the same key. A first tail read failure is a refusal; a later read
failure is `Unavailable`. Configuration writes use `Aborted` only when their revision is stale: read the
configuration again before repeating the change. A validation problem in a readable file is returned by
`GetConfiguration.problem`; an unreadable configuration or secrets file is `Unavailable`.

## Unary JSON examples

Set `COAGENT_TOKEN` to the token printed by `coagent token`. JSON int64 values are returned as strings.

```sh
curl --unix-socket ~/.coagent/api.sock http://localhost/coagent.v1.SessionService/CreateSession \
  -H "Authorization: Bearer $COAGENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"work_dir":"/absolute/project/path"}'

curl --unix-socket ~/.coagent/api.sock http://localhost/coagent.v1.SessionService/SendInput \
  -H "Authorization: Bearer $COAGENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"session_id":"1","text":"/status","idempotency_key":"status-1"}'

curl --unix-socket ~/.coagent/api.sock http://localhost/coagent.v1.SessionService/GetTurnOutcome \
  -H "Authorization: Bearer $COAGENT_TOKEN" -H 'Content-Type: application/json' \
  -d '{"session_id":"1"}'
```
