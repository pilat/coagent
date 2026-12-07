# ADR-0116: A temporary project is a directory under the temporary root

- **Status:** Accepted
- **Date:** 2026-12-05
- **Amended by:** [ADR-0124](0124-every-registered-project-is-listed-by-its-directory.md)

## Context

A web client wants a "scratch" start: a session that runs somewhere without the operator first naming a folder.
It must not clutter the project list once the work is over, and it must get the same confinement as any other
session. A project is one `projects` row keyed by its absolute work directory; `ListProjects` lists the
non-hidden direct children of the projects root, and Telegram's `/new <name>` reopens only those.

Marking scratch projects needs some durable fact. A column or attribute would need a migration, a writer on
every creation path, and a rule for rows created before it existed or by hand.

## Decision

A project is temporary exactly when its work directory is a direct child of `<projects root>/.temporary`.
Nothing is stored: `projectpath.IsTemporaryPath` derives the flag from the path and the configured projects
root wherever it is reported. The dot keeps the directory from colliding with a sanitized project name and from
being listed as an ordinary project.

`CreateProject` with `temporary` creates or opens `<projects root>/.temporary/<name>`. An empty name generates
`tmp-MMDD-HHMM-xxxx` with a random suffix and creates the folder exclusively, so a generated name never
reopens an existing folder. Registration is the ordinary `GetOrCreateProject`, and sessions there get the same
project confinement as anywhere else.

`ListProjects` lists a temporary project, flagged, only while it has a live root by the same rule that
`ListSessions` uses; ordinary projects are listed as before. `ListSessions` rows carry the same flag. Telegram's
project picker leaves temporary projects out, because `/new <name>` reopens only the projects root.

Nothing deletes a temporary project's folder or registration when its sessions end.

## Consequences

- No migration, no new state and no writer to keep in step: moving a folder in or out of `.temporary` changes
  its kind, and a hand-made folder there counts as temporary.
- Changing `projects.root` moves the temporary root with it. Temporary projects under the old root are then
  neither temporary nor ordinary and are not listed, as ordinary projects outside the root already are not.
- Folders and project rows accumulate until the operator removes them. A cleanup policy is future work.
- A temporary project hidden from `ListProjects` still resolves for `CreateSession` and `CreateProject` by
  path or name, so a client that remembers it can reopen it.
- `ListProjects` costs one extra indexed query over the temporary projects' ids.

## Alternatives Considered

- **A `temporary` column or project attribute.** It needs a migration, every creation path must set it, and it
  can disagree with where the folder actually is.
- **Temporary projects in the system temp directory.** A reboot or tmp cleaner deletes work a session may still
  need, and the folder would sit outside the projects root that operators already confine and back up.
- **Deleting the folder when the last session ends.** Destructive, irreversible, and racy against a session
  that is about to be created there; the operator removes scratch folders by hand.
- **Listing temporary projects always.** They would crowd out real projects in every picker within days.
