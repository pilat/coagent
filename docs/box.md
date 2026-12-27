# Project boxes

## Requirements

Sessions need rootful Docker Engine on the same machine, tested with 29.1,
without user-namespace remapping. Rootless Docker or remapping changes the host
ownership of files created by the operator's id. The service user must be
allowed to use Docker, usually through the `docker` group. Membership gives the
equivalent of root access to the host. After joining the group, use
`coagent restart` to give the service its new membership.

Fetch the image before the first session:

```sh
docker pull buildpack-deps:noble-scm
```

Otherwise the first session waits while Docker fetches it. A stop cancels that
preparation. Fetch it first when upgrading with leftover background processes:
their recovery keeps its existing 30-second deadline.

## What a box shows

Every project has one container and one volume, shared by its session trees.
The container runs while at least one agent is inside and stops after the last
one leaves. A temporary project has a box of its own.

| Mount | Access |
| --- | --- |
| The project's own folder, at its absolute host path | Read-write |
| Its process directory, at the same path under the coagent home | Read-write |
| The runtime directory, at `/run/coagent` | Read-only |
| The box volume, at the service user's `HOME` path | Read-write |

Nothing above the project's folder or in a neighbouring project is mounted.
A project inside a larger repository, a Git worktree or a submodule therefore
has no working Git repository or shared files above it. Open the repository's
root as the project when those are needed.

Agents and commands use the operator's user id, primary group and supplementary
groups. `sudo` gives root inside the container for package installation; do not use it on project files.
Installed packages remain in the container; home files remain in its volume.
The box has 4 GB of memory without swap and a limit of 2,048 processes. It has
no network yet, so package downloads, pushes and network tools cannot work.
Trees in the same project are not isolated from each other.

## What does not start

- A missing folder must be restored before its sessions can run again.
- A path through a link is refused. Open its real path as a new project; the
  earlier sessions remain readable. If the home itself uses a link, set `HOME`
  to its real path before starting the service.
- A folder that contains the coagent home, or lies inside it except below its
  project and worktree folders, is refused to keep the service's secrets out.
- A system folder such as `/etc`, `/usr/local` or `/run` is refused: preparing its box would write to it as root.
- If a folder changes while Docker starts, the mount comparison refuses it and
  stops the container. Restore the intended folder and retry.

## Looking inside and removing a box

Use Docker's own commands; select the container and volume belonging to the
intended coagent home and project:

```sh
docker ps -a --filter label=coagent.home
docker volume ls --filter label=coagent.home
docker exec -it <name> bash
docker rm -f <name>
docker volume rm <name>
```

An interactive shell works while a session keeps the container running.
Removing the container loses packages installed into it; removing the volume
loses the box's home and caches. Project files and captured process output stay
on the host. Active turns recover after an unexpected container loss. A tree
that prevents ten searches for its processes causes the whole box to stop,
including the project's other agents.
If retained links or other changes prevent a start, remove its container, then its volume if needed.
Processes with unreadable marks, including `ssh-agent` and `gpg-agent`, outlive
their tree until the container stops.
