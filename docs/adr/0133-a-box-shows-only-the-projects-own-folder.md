# ADR-0133: A box shows only the project's own folder

- **Status:** Accepted
- **Date:** 2026-12-27
- **Amends:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — only the project's own folder is mounted, not the Git working tree around it; a path through a link is refused; mounts are compared after every start; a tree that cannot be searched for ends its whole box

## Context

ADR-0131 mounts the Git working tree that holds a project, and the shared Git directory if that lies elsewhere. The server asks Git where they
are, does not trust the answer, and keeps a list of every tree it ever mounted. Building it showed three things:

- Git's answer follows `core.worktree`, a setting that any command in a box can write, and no option switches that off. With it set to the folder
  above the project, Git names that folder, and the box would get every project beside it.
- Docker resolves the path of a mount again at every start of a container. A folder that another box swaps for a link after the check is
  followed to its target.
- Checking Git's records and keeping the list were the largest part of the new trust boundary, and served only projects that are not the root
  of their repository.

## Decision

**A box shows the project's own folder, read-write, at its own path.** Nothing above it, and no Git directory elsewhere. The server runs no Git in a
project and reads none of its records. The other mounts of ADR-0131 stay: the project's process directory, the runtime directory, the box volume.

**A project starts only if its path has no links.** If the real path of the folder differs from the registered one, the project does not start,
and the message names the real path. A command in some box may have put the link there, and one comparison needs no list. This replaces the list
of mounted trees and its rule. The refusal of a folder that contains the coagent home, or lies inside it anywhere but below its folders for projects and worktrees, stays.
A system folder is refused as well, if it holds a path that the server writes while it prepares a box (`/etc/passwd`, `/usr/local/bin/sudo`) or that a box
mounts for itself (`/proc`, `/run/coagent`). The preparation runs as root, and with such a folder mounted it would write those files onto the host.

**The server compares what is really mounted.** After every start, and before anything runs in the container, it reads the container's mounts from
the kernel and compares them with the folders it checked. If they differ, it stops the container and reports an error.

**A tree that cannot be searched for ends its whole box.** A container at its process limit admits no new process, so the server cannot look for the tree's
mark in it. After ten failed attempts it stops the container, although ADR-0131 lets the project's other trees go on.

## Consequences

- In the box of a project that is a folder inside a larger repository, a Git worktree or a submodule, Git does not work, and whatever lies above the
  folder is missing: the repository's root files, shared settings, sibling packages. The remedy is to open the repository's root as the
  project. The session prompt says so. Worktrees that earlier versions made for `/gwt` are such projects.
- A project registered through a link has to be opened again by its real path, as a new project. Its old sessions stay readable but do not run.
- Where the home itself is reached through a link, as on Fedora's Atomic desktops, no project under it starts unless `HOME` is the real path.
- A tree that fills its box to the process limit takes the project's other agents with it. Their turns are recovered like any lost agent's.
- A box can no longer write the rest of a larger repository, or widen its mount by removing a `.git`. Those two accepted risks of ADR-0131 are gone.
- Git in a box still does not prune worktree records by itself: a repository's root may have worktrees elsewhere, which look deleted there.
- If a command replaces a folder in the box's home with a link into a mounted folder, Docker creates empty folders owned by root there at the next start before mount comparison refuses it; removing the container and its volume repairs the box.

## Alternatives Considered

- **The working tree, found by reading Git's own small records.** It works without Git's answer, but costs the parsing of files that a box writes, a check
  that each record points back, and a list of folders for the link rule.
- **Links allowed outside every registered project.** The projects table holds the link, not the folder behind it. Once a link points elsewhere, the old folder
  is in no list, and a link planted there is followed.
- **Mounting through an open descriptor of the checked folder.** A container keeps its mount paths across starts, and the descriptor does not outlive the server.
