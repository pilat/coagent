# ADR-0126: A session sends a file as a copy announced by one output row

- **Status:** Accepted
- **Date:** 2026-12-08
- **Amends:** [ADR-0123](0123-the-local-api-serves-a-tool-call-by-its-id-and-clients-read-tool-output-masked.md) — a sent file is served as it is; a file with a registered secret is refused when it is sent
- **Amended by:** [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) — the server checks a sent file for registered secrets and reads it through the agent
- **Amended by:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — `send_file` opens what the box can read; commands in the box can change the kept copy

## Context

A session could answer only with text. An operator who wanted the report, the picture or the archive a session had made needed access to the machine. The
operator asked to receive files in Telegram and to download them in the web client.

A file differs from everything the output log has carried so far. It can be large. Its source lies in a directory the session can change after the call. Its
bytes cannot be masked without breaking them, while ADR-0123 masks registered secrets in all tool output that clients read. And a Telegram chat can take it much
later than the session sent it, after a restart or a change of focus.

## Decision

A root sends a file by calling `send_file` with its path. The daemon does nothing on its own.

The tool opens the file under the session's effective policy, the rule that `read` obeys. There is no second list of paths. During the call it copies the file to
`project-<id>/sent-files/<session>/<random>/<name>` in the project's process directory, which sandbox-enabled sessions cannot write. The copy, not the original, is what everybody reads
afterwards.
The last path element is reduced by the rule uploaded input files already have ([ADR-0125](0125-input-files.md)).

The call is refused, with the reason for the model, when the file is over 50 MB, empty, or contains a registered secret. 50 MB is what Telegram lets a bot send. The secret is found by
the literal match that masks text elsewhere.

The result commits one ordinary message row in the same transaction as the tool result. The row's `file` has the copy's path and size, and its text names them for readers
that do not know the field. `GetOutputFile` reads the bytes, addressed by the row, in parts of at most 1 MiB with an offset, and says how many bytes follow.
The read is addressed by the row and keeps a rooted open beneath the project's `sent-files` directory, refusing a copy reached through a link at or beneath its project's directory or one whose type or size changed on disk.

The tool reports the file as a part of its result (`tool.Result.SentFiles`), beside the direct messages it resembles, and the session writes the row.
`internal/sessionfile` keeps the copy and reads it. Delivery gets one more method, `ChatTransport.SendFile`.

Access follows the root, as for every read: whoever may read the root's output may read its sent files. The Telegram manager uses the same call as the web client. It sends
a picture as a photo and everything else as a document, with its existing cursor.

## Consequences

- A session that was misled, for example by text on a web page, can send any file its policy can read, such as a private key. That file is then in the operator's chat, on
  Telegram's servers, and readable by an app token whose scope covers the root. The session could already read such a file and send it over the network, which coagent does not
  confine. An operator's `deny` rule covers this tool as it covers `read`.
- A registered secret inside a compressed or encoded file is not found. A credential that is not in coagent's configuration is never looked for.
- "Sent" means the file was accepted and announced, not that a chat has received it.
- The bytes are those of the moment of the call, after edits, restarts and retries.
- Copies are never deleted. Each call can cost up to 50 MB of disk.
- Telegram may receive a file twice when the daemon stops between the send and the cursor, as with text.
- A subagent cannot send a file, because it has no output log. Its parent sends it.

## Alternatives Considered

- **Only the project's files may be sent.** It would stop a misled session from using this tool on a private key, and would leave `curl`. An ordinary request, "send me that PDF from my
  documents", would fail.
- **A list of refused paths.** Coagent ships no credential path lists. A list would miss most credentials and look like protection.
- **Keep the original path and open it at delivery.** It saves the disk. The file could have changed or gone, and the daemon, outside the sandbox, would open a path that the session can
  replace with a link to something it may not read.
- **Mask the bytes.** The operator would get a changed file that may no longer open.
- **No bound in the tool.** The web client could take any size. The model would hear "sent" for a file that Telegram then refuses.
- **A download by path.** A token could then read every file the daemon can. A row addresses only what a session sent.
- **A new row type.** It needs a migration of the output log, and every client that does not know it would show nothing.
- **The manager reads the copy from disk.** It shares the filesystem, and it would be shorter. Telegram would then have a way to files that no other client has.
- **The tool writes the row through a port of its own.** The row would commit apart from the tool result, and a crash between them would lose the file or
  announce it twice.
