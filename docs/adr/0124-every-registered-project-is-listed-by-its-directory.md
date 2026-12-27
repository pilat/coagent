# ADR-0124: Every registered project is listed by its directory

- **Status:** Accepted
- **Date:** 2026-12-07
- **Amends:** [ADR-0116](0116-a-temporary-project-is-a-directory-under-the-temporary-root.md) — ordinary projects are listed wherever their directory is, and only while it exists
- **Amended by:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — a worktree's folder is listed like any other project

## Context

Any folder can be a project: an operator's first session in it registers one `projects` row, keyed by the absolute
directory. Telegram's `/spawn <path>` did that from the start. `ListProjects` nevertheless returned only direct children of
the projects root, as names. The reason was one client: `/new <name>` opens `<projects root>/<name>`, so a listed project from
elsewhere would have opened the wrong folder.

The operator wants to start work in any folder from the web client and to find it there afterwards. A coordinator could
already use such a project by name ([ADR-0097](0097-orchestrator-mode-is-a-human-granted-capability-on-an-ordinary-root.md)), because it looks through every registered row. The operator could not
see what the coordinator saw.

Two more facts shaped the decision. Names repeat once folders come from anywhere, and the web client knew a project by its
name only. And an operator's `CreateSession` did not look at the directory: a mistyped path registered a project for good and
left a live session that could not run.

## Decision

`ListProjects` returns every registered project that is not hidden, whose directory exists and which is not a coagent-created
worktree. The worktree test is the path layout that the coordinator's `spawn_session` uses. Temporary projects keep the rule
of ADR-0116: listed only while they have a live root. Order is by last activity, as before.

A project is identified by its directory. `Project.work_dir` carries it, and it is what `CreateSession` takes.
`SessionSummary.project_work_dir` is the directory of the project that `project_name` names, so a client can group roots,
those in worktrees included, without comparing names.

`Project.under_projects_root` says that the directory is directly under the projects root, where `CreateProject` creates
and opens projects by name. Telegram's `/new` list shows only those. The restriction now lives with the client that needs it.

A project is still registered by starting its first session there; there is no call that registers a folder without one. An
operator's `CreateSession` refuses a path that does not exist or is not a directory before anything is registered. An app and a
coordinator still use registered projects only.

Nothing is stored. All of this is derived from the row, the configured roots and the file system on each read.

## Consequences

- The operator sees the projects a coordinator can use, except temporary ones whose sessions ended: those are not listed, but
  a coordinator can still name them.
- An app's list is filtered by its project scope as before, so it now also reads names and directories of registered projects
  outside the projects root that its scope covers.
- A client that starts in a listed project has to pass `work_dir` to `CreateSession`. Going through `CreateProject` with the name
  was right while only children of the projects root and temporary projects were listed; for any other project it opens or
  creates a different folder, `<projects root>/<name>`.
- A project leaves the list when its folder is gone and returns with it. `/new <name>` still creates the folder again; the web
  client no longer does.
- There is no way to take a project off the list except by removing its folder. The `hidden` column exists and is respected,
  but nothing sets it, and nothing clears it on rows that have it.
- Every `ListProjects` call inspects the directory of each registered project that is not filtered out before.
- [ADR-0040](0040-gwt-forks-a-worktree-off-the-remote-default-branch.md) got worktrees out of the `/new` picker for free, because it listed direct children only. They are now left out by
  an explicit check of the path.
- After a change of `projects_root` or `worktrees_root`, temporary projects and worktrees under the old root are listed as
  ordinary projects while their folders exist.

## Alternatives Considered

- **A request flag that widens the list.** Existing callers keep the old answer, but a script then has to know that the
  default is incomplete for a reason that belongs to Telegram.
- **`/new <name>` opens any registered project by name.** No flag is needed, but `/new api` could open a different folder than
  before, and a shared name would need a refusal that lists paths.
- **A call that registers a folder without a session.** The first session does it already. A second way to register would
  need its own rules for apps and coordinators.
- **A call that lists the host's directories, for browsing.** New surface that shows the host's file names to every client.
  A typed path is enough.
- **Only projects registered from now on.** The table has no dates, so this needs a migration to hide folders the operator
  really worked in.
- **The check in `GetOrCreateProject`.** The store is persistence and also registers worktrees; the refusal is an answer to the
  operator and belongs to the use case that gives it.
