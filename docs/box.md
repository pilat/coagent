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

## Image

`box.image` selects the image for boxes created after the change:

```yaml
box:
  image: buildpack-deps:noble-scm
```

An empty or omitted image uses `buildpack-deps:noble-scm`. Changing it does not
replace an existing container. Names starting with `-` or containing whitespace
or control characters, including NUL, are refused.

The image must provide `sh`, `bash`, `git`, `cut`, `grep`, `readlink`, `setpriv`, `sleep`,
`env` and `tzdata`, plus glibc for a self-built server that links to it. The
first start reports a missing `cut`, `grep`, `readlink`, `setpriv` or `sleep` by name.
Without `tzdata`, a server with a named `TZ` silently schedules in UTC inside
the box. The agent can install other tools through the egress proxy.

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
The box has 4 GB of memory without swap and a limit of 2,048 processes.
Trees in the same project are not isolated from each other.

## The network

The box has no network card. Each agent's loopback relay passes connections to
`/run/coagent/egress.sock`, where the server admits its tree token and proxies
HTTP requests and tunnels to public hosts. HTTPS passes through unopened.
Package installs with `sudo apt-get`, `curl`, public Git repositories over HTTPS,
`webfetch` and MCP servers that use proxy settings work through it.

Each `docker exec` sets `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` in both upper
and lower case, plus `NODE_USE_ENV_PROXY=1`. `NO_PROXY` is
`localhost,127.0.0.1,::1`, so programs reach servers started inside the box
directly. The container's creation arguments stay unchanged and existing boxes
keep their installed tools.

The box has no DNS of its own; programs that resolve a name before using the proxy fail with a name error.
The proxy refuses loopback, private, link-local, metadata and overlay addresses,
the server machine's own addresses and every network it is directly attached
to; global IPv6 interface prefixes narrower than /64 cover their containing /64.
It checks the resolved address immediately before connecting and sends
redirects back to the client. A box can send its work to any public host.
Closing a client cancels its pending dials and requests. Both ends of active
connections close when its agent ends, including half-closed tunnels and stalled
uploads. Idle upstream connections are shared and may remain for up to two minutes
after an agent ends; proxy shutdown closes them. Request and response headers are limited to 128 KiB;
bodies keep streaming without a size limit. `websearch` runs on the server and
can still reach a search server on the operator's LAN.
Refusals name the requested host and explain the rule without exposing resolved
addresses. `webfetch` preserves the first line of the proxy's 403 or 502 explanation.

Programs that ignore the variables have no network, including SSH by default,
`ping`, UDP clients and the JVM. SSH needs a `ProxyCommand`; Maven and Gradle
need their own proxy settings. Older Node versions may ignore
`NODE_USE_ENV_PROXY`. A host Unix socket inside the project's folder remains
reachable.

## When a folder is replaced

If the host folder is replaced, any agent of the project can report it. Before
any session's next activation, including a new session or one whose agent has
left, the server ends neighbours with no active run, process, open read or pending
process recovery, including suspended sleepers, and waits for neighbours already
leaving so the container can stop and mount the new folder. A held tree lock or
a neighbour that misses the deadline also keeps the old folder mounted.

- A message to a neighbour while it is leaving can restart it in the old container, keeping the old folder mounted for both until a quiet moment.
- Two simultaneous activations can both keep the old folder; schedules on the same short interval can repeat this on every tick.
- `/stop`, `/kill`, `/clear` and new messages to the activating tree wait up to 30 seconds while it waits for neighbours.
- An idle neighbour that hangs can miss the deadline; the next activation still succeeds.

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
on the host. Reusing a box name for another folder replaces its volume only if
the volume is labelled for this coagent home.
Active turns recover after an unexpected container loss. A tree
that prevents ten searches for its processes causes the whole box to stop,
including the project's other agents.
If retained links or other changes prevent a start, remove its container, then its volume if needed.
Processes with unreadable marks, including `ssh-agent` and `gpg-agent`, outlive
their tree until the container stops.

During startup cleanup, a box is removed only when the host reports that its labelled
project folder does not exist. Other inspection errors and a file in place of
the folder keep the box. The container is removed first, then its volume; a
failure is logged and a later start can finish the removal. A folder on an
unmounted disk counts as gone. Removal loses installed tools and the box's home,
never project files or the project's process directory.

An unresponsive network mount can hang a server start while it inspects project folders.
