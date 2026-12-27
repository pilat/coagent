# ADR-0125: An input names its files by path, and the daemon writes the note

- **Status:** Accepted
- **Date:** 2026-12-08
- **Amends:** [ADR-0034](0034-vision-via-referenced-tool-result-attachments.md) — files come with an input through the local API, and Telegram's files are no longer in the system temp directory
- **Amended by:** [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) — the agent writes and inspects input files; the server writes the note; an operator may name any regular file the tree's policy lets the agent read, and a file it hides is refused as missing
- **Amended by:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — a path an operator names is looked up in the box; commands in the box can change uploaded files

## Context

Only Telegram could give a session a file. The manager saved it in the system temp directory, wrote a note with its name,
size and path, and sent the note as the text of an ordinary input. Every other client would have had to repeat this, and the
web client cannot: it has no filesystem in common with the daemon.

The note was also the whole input. An untitled session took its first line, "The user attached a file:", as its title, a caption
such as `/skill review` was not a command, and a client that lists inputs could show only the rendered note. A sandbox rule
`deny: /tmp` hid the files from the session they were meant for.

ADR-0034 decided that a file reaches the model as a path, that an image is seen through `read`, and that managers pass only
strings. It left "upload-attached media" for a time when there is evidence. The operator now asks for files in the browser.

## Decision

`coagent.v1` speaks in paths. `SendInput` takes `file_paths`, and the daemon writes one note about them, after the sender's text,
in one format for every client. `SessionInput` returns the text as it was typed and the files as data.

For a client without the daemon's filesystem, `UploadFile` takes a name and bytes and returns a path. The file is kept at
`project-<id>/input-files/<session>/<random>/<name>` in the project's process directory. A sandboxed session always reads that directory and
never writes it. An upload is one unary call; over HTTP the existing 8 MiB request bound applies. The Telegram manager
uses the same two calls over its in-process connection, which has no such bound, so its files up to 20 MB still pass.

A client's name shapes only the last path element and is reduced to Unicode letters, combining marks, digits, `.`, `_`,
`-` and ASCII space, with every other character replaced by `_`. The model passes the path to a shell, and a forwarded
file's name is chosen by a third party, so it must not carry shell syntax.

An operator may name any regular file. An app may name only regular files in that root project's input-files directory.
Outside paths are refused before the daemon looks at them. A link out of the directory is refused in the same words
as a missing or non-regular file.

A new leaf package, `internal/sessionfile`, keeps these files on disk, checks named ones and writes the note. The daemon is its first user. The store
keeps the files and the typed text as data beside the composed input, and `llmwire` now owns what counts as an image a model can see and how large it
may be.

The model side of ADR-0034 does not change: no image or document parts in user messages, no pixels in the transcript.

## Consequences

- One note and one place for every client. The web client and scripts get input files without writing a word for the model.
- The text comes before the note, so titles and commands are read from what the sender typed. `/skill` works with a file. Commands that
  never reach the model are refused with one.
- An app does not learn whether a file outside its project exists, or how big it is. It can still write any path in its text, and the session
  opens it under its own policy.
- The daemon looks at an operator-named file outside the sandbox: its size and its first bytes.
- Uploaded files are never deleted, like process output.
- A file named by path is not copied, so the model reads what is there when it opens it.
- Inputs from before this change keep the note in their text.

## Alternatives Considered

- **Each client writes its own note.** It needs no new field on `SendInput`. The wording would drift, titles and commands would stay wrong, and
  no client could list an input's files.
- **Bytes in `SendInput`.** One call instead of two. A retry would send the bytes again under the same key, and a client that has a path would
  still need the other form.
- **Image parts in user messages.** It saves one `read` call. ADR-0034 rejected it: it needs a second way for pixels to enter the transcript, and
  every driver would change.
- **Chunked or streamed upload.** Bigger files from the browser. Clients that share the filesystem can already name a path, and the browser's
  ordinary case is a screenshot.
- **An app names files inside its project too.** A session can put a symlink there, so the check would need a rooted open. The app loses
  nothing: a path in the text works.
- **No new package.** The daemon could keep the files. Tools that keep files for the operator would then need a copy of that code, because `tool/builtin`
  and the daemon may not import each other. `coagenthome` only names paths, and `safefile` is a session's authority over the host's files, not the
  daemon's own writes. `sessionprompt` renders text when a message enters the transcript, while this note is part of the stored input, like the
  completion text that each producer writes itself.
