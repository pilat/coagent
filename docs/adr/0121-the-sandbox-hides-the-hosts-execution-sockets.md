# ADR-0121: The sandbox hides the host's execution sockets

- **Status:** Superseded by [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md): the masks go with the sandbox; a box has only what is mounted into it, sockets inside a mounted folder included
- **Date:** 2026-12-06
- **Amends:** [ADR-0063](0063-explicit-filesystem-boundary.md) — the global section opens with masks of the host's execution sockets
- **Amended by:** [ADR-0130](0130-marketplace-git-runs-outside-the-sandbox.md) — marketplace Git no longer runs under the global rules

## Context

[ADR-0063](0063-explicit-filesystem-boundary.md) keeps the host readable and accepts that a session can use the service
behind any socket it can reach. A read-only mount does not stop `connect()`: the kernel checks write permission on the
socket inode, not the mount flags. Some services behind those sockets run arbitrary commands for any caller with the
operator's uid or group, outside every coagent rule. On the owner's host a session ran
`systemd-run --user --wait touch <path>` and created a file it could not write directly, through
`/run/user/<uid>/bus`. The systemd user manager's private socket, rootless Podman, Docker, LXD, libvirt, tmux, X11 and
Wayland give the same reach. The filesystem boundary therefore did not bound what a session could do on the host.

No general rule exists on the kernels coagent runs on today. Landlock ABI 9 (`LANDLOCK_ACCESS_FS_RESOLVE_UNIX`)
restricts `connect()` to pathname sockets by path, and ABI 6 scopes abstract sockets to their Landlock domain; the
owner's host offers ABI 1. Seccomp sees the address of `connect()` only as a pointer, so it can refuse Unix sockets
wholesale or not at all. Abstract-namespace sockets belong to the network namespace, which sessions share with the
daemon by ADR-0063.

## Decision

- **The masks.** Every compiled policy carries coagent-owned denies right after `allow / ro`: `/run/user` (every login
  user's runtime directory, with the user systemd manager, the session D-Bus, rootless Podman and Docker, Wayland,
  audio servers and the gpg and ssh agents), `/var/run/docker.sock`, `/run/podman`, `/run/libvirt`, `/var/lib/lxd`,
  `/var/snap/lxd/common/lxd`, `/var/lib/incus`, `/var/snap/multipass/common/multipass_socket`, `/run/screen`,
  `/run/screens`, `~/.screen`, `/tmp/.X11-unix` and `/tmp/tmux-<uid>`. A directory becomes an empty tmpfs and a socket
  an empty file. A masked directory also hides what the host creates in it later.
- **Position.** These are implicit defaults, not tail masks like the web-token directory: an operator rule naming a
  masked path or a path beneath it reopens just that, for example `allow: /run/user/1000/gnupg/S.gpg-agent.ssh`. A
  broader allow does not: compilation repeats each mask after any allow naming one of its ancestors, so `allow: /`,
  `allow: /tmp` with `mode: rw` or a project rooted above a mask leaves it in place, and a reopening rule written
  before such a broader allow is covered again.
- **Presence.** A masked location may not exist, for example without Docker. Its mask is compiled anyway, so the
  digest does not depend on which services run, and masks nothing until the target exists; every launch probes again.
  Compilation creates `/tmp/tmux-<uid>` with mode 0700 when it is missing, as tmux itself would, so a tmux server
  started later lands under the mask. Only a directory or a socket counts. The last path component is never resolved,
  so a link someone planted in the world-writable `/tmp` cannot move a mask onto another path; it reads as absent. These
  are the only effective denies whose absent target is not refused, and an absent one never stands between a writable
  grant and a read-only carve-out beneath it.
- **Environment.** The sandboxed environment is unchanged. `SSH_AUTH_SOCK`, `DBUS_SESSION_BUS_ADDRESS`,
  `XDG_RUNTIME_DIR` and `DISPLAY` keep their values. A variable naming a hidden path fails at `connect()`; one naming
  an abstract address, such as `DISPLAY` for most X servers or a `unix:abstract=` bus from `dbus-launch`, still
  connects (see Consequences). A variable is not a boundary, since a session can set it, and clearing `SSH_AUTH_SOCK`
  would undo the operator's rule reopening the agent.
- **Scope.** The system D-Bus stays reachable: polkit refuses a session's `systemd-run` without `--user` with
  "Interactive authentication required", while read-only `systemctl status`, `resolvectl` and `hostnamectl` keep
  working. The daemon's `api.sock` and `daemon.sock` stay reachable; the token remains their boundary. With the
  sandbox disabled nothing changes.

## Consequences

- A session no longer reaches the user's systemd manager, the session bus, Podman, Docker, LXD, Incus, Multipass or
  libvirt, X11 or Wayland pathname sockets, or tmux and screen servers at their standard locations. File tools refuse
  reads there.
- **The SSH and GPG agents are hidden as well.** Where the agent lives in the runtime directory, sessions lose
  `git push` over SSH and SSH- or GPG-signed commits until the operator allows the agent socket by its exact path, in
  the global rules so marketplace Git gets it too. That rule lets a session sign as the operator wherever the key is
  accepted, including an sshd on the same host.
- Secret Service keyrings sit behind the session bus; allowing the bus for them reopens the user manager with it.
- stdio MCP servers started with `docker run` and test suites that drive Docker or testcontainers stop working in a
  session unless the operator reopens the socket.
- A masked location a service creates after a long-lived process started, such as `/run/podman` or `/run/libvirt`,
  stays visible to that process until it is relaunched; new commands mask it.
- **Docker's and Multipass's sockets are masked by their own paths.** When the daemon recreates one, processes already
  running in a sandbox (background processes, MCP and language servers) see the new socket until relaunched;
  socket-activated Docker keeps the socket across service restarts. Removing and recreating a masked directory on the
  host has the same effect, as ADR-0120 notes for its own mask.
- **Sockets with random names in `/tmp` stay reachable**: the default `ssh-agent` and forwarded-agent directories
  `/tmp/ssh-*`, Java attach sockets `/tmp/.java_pid<pid>` that load code into the operator's JVMs, .NET diagnostic
  sockets. Rules name fixed paths, so the operator cannot deny them one by one; a fixed agent path (`ssh-agent -a`) or
  `deny: /tmp` are the levers. So does any socket in another place, such as an IDE daemon under the home directory, a
  `TMUX_TMPDIR` or a custom `DOCKER_HOST` path.
- **Abstract-namespace sockets stay reachable, and on Linux X11 that is the default.** Xorg, Xtigervnc and Xwayland
  listen on `@/tmp/.X11-unix/X<n>` as well as the path, and libxcb tries the abstract socket first, so masking
  `/tmp/.X11-unix` does not stop a session that sets `DISPLAY`. Debian and Ubuntu X11 desktops grant
  `xhost +si:localuser:$USER`, which admits any client with the operator's uid without a cookie, and `~/.Xauthority` is
  readable under the host default; either lets a session send input to the operator's windows. A session bus started
  by `dbus-launch` listens on `unix:abstract=…` and stays reachable the same way. The levers are the operator's: start
  the X server with `-nolisten local`, run `xhost -si:localuser:$USER`, add `deny: ~/.Xauthority`. Landlock ABI 6 on a
  6.12+ kernel can close it in coagent later. Where `/tmp/.X11-unix` is itself a link, as under WSLg, the pathname
  sockets stay reachable too.
- Polkit's answer depends on the caller's login session. The refusal above was checked for the installed service
  only; a daemon started by hand inside a desktop session may be granted more.
- `XDG_RUNTIME_DIR` names a directory that does not exist inside the sandbox; tools behave as they do without a login
  session. A daemon running with `TMPDIR` under `$XDG_RUNTIME_DIR` leaves sandboxed tools without a temporary
  directory.

## Alternatives Considered

- **Seccomp refusing `socket(AF_UNIX)`.** General and it covers abstract sockets, but it breaks every Unix socket a
  session legitimately uses: a local database's default socket, Python's forkserver start method and test suites that
  listen on a socket, coagent's own among them.
- **A network namespace.** It cuts abstract sockets only, and ADR-0063 rejected it for what it does to host services
  and ports.
- **Landlock now.** ABI 9 with ABI 6 is the general rule and should replace the list where the kernel has them. The
  owner's host has ABI 1, so it could be neither used nor tested here, and applying it needs a launcher stage: setpriv
  has no flags for it.
- **Clearing socket variables.** Not a boundary, and it defeats the operator's reopening rule.
- **Masks at the end, like the web-token directory.** No rule could reopen the agent for `git push`; the operator would
  choose between signing and the whole sandbox.
- **A private `/tmp` or `/run`.** It would hide the random-named sockets too, but `/tmp` holds files sessions read,
  such as Telegram attachments, and scratch space an operator grants, while `/run` holds the resolver configuration and
  database sockets. Left to a separate decision.
- **Masking the system bus.** Polkit already refuses execution there for the installed service; a mask would only cost
  diagnostics.
- **A filtering D-Bus proxy.** It could expose a keyring without the user manager, at the cost of a new process and
  lifecycle; deferred until an operator needs it.
