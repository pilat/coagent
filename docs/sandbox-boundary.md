# Sandbox boundary

A sandbox-enabled session runs one compiled policy: an ordered list of
allow/deny rules. Evaluation walks the list and the **last matching rule
decides**. Coagent ships no rules of its own about the operator's credentials — no
built-in credential list, no built-in writable directories, no per-tool
profiles. Every operator rule names a path on the operator's machine, which is
knowledge coagent does not have. The rules coagent adds mask its web-token
directory, its agent socket and the standard locations of the host's execution sockets.

## The model

The list is not empty, though. It has implicit defaults, best understood as
invisible rules at the head of two sections:

```
1  allow  /                  ro     implicit default — heads the GLOBAL section
2  deny   <execution sockets>        implicit default, repeated after any broader allow
3  <the operator's global rules>     written under them
4  allow  <project root>      rw     implicit default — heads the PROJECT section
5  allow  <work directory>    rw     implicit default, only when it differs from the project root
6  allow  <repository .git>   rw     implicit default, when an earlier build's root has a stored repo_root
7  <that project's rules>            written under them
8  allow  <project process-output dir> ro   mandatory last entry of the PROJECT section
9  deny   ~/.coagent/web/               mandatory mask of coagent's web token, after everything
10 deny   ~/.coagent/agent.sock         mandatory mask from the agent's commands
```

The whole host is readable by default and not writable. The session's project
is writable without being mentioned anywhere — the `projects:` map attaches
*rules* to a project, it does not grant the project.

Because the project's default sits after the global rules, a broad global rule
such as `deny: ~/` cannot make the project unwritable; it still denies
everything else under `~`. A rule inside the project's own section can make it
unwritable, and an explicit `deny` naming the project root exactly is honoured
as deliberate — but a broader rule in that section that buries the project
incidentally is refused as a configuration error.

A root made by an earlier build whose stored `repo_root` names a main repository inherits that project's
rules and may add its own.

Process output is agent-owned: the project's section ends with mandatory
read-only access to `~/.coagent/processes/project-<id>/`, after its configured
rules. This applies to that project's sessions, including subagents, and keeps
`read`, `tail` and Bash able to inspect output even under
`deny: ~/.coagent`. It does not reopen secrets, the database or other projects'
output, and sessions cannot alter the captured files. Verified MCP-skill files
also live there: sessions can read and execute them, while the agent writes
them. Input files sent through `UploadFile`, including Telegram's documents, photos, videos and audio,
also live there and remain readable under the same exception. The directory exists
before process launch so files created later remain visible.

A root's `send_file` tool follows the same effective policy as `read`, opens without blocking on a FIFO,
and checks the bytes through that handle before copying them into `sent-files` beneath this directory.
It refuses empty files, files over 50 MB, and literal matches of credentials registered from coagent's
configuration. It cannot detect encoded or compressed secrets, or credentials not registered there.
Any file its policy permits may be sent, including a private key unless an operator rule denies it.
The copy is kept indefinitely. `GetOutputFile` reads its exact bytes under the same root authority as
`ListOutput`, including app project scope; it keeps a rooted open and refuses a copy reached through a link at
or beneath its project's directory, or whose size changed. A session with the sandbox off can still overwrite
a copy's bytes in place, as it can any file of the daemon's user. Later edits to the source do not change the copy.

The web client's operator token is coagent's own file, so the list ends by
masking the directory that holds it, `~/.coagent/web/`; no `allow` reopens it.
Coagent creates the directory before any process starts, and the empty mount
over it also hides a token written later. The browser keeps its own copy of the
token in its profile, outside this mask: on the daemon's host, deny the browser
profile directory yourself or open the web client from another device.

## The agent and its commands

Each session tree has its own agent process. With the sandbox enabled, it runs
inside an outer Bubblewrap box, and Bash, MCP, LSP, shell capture and confined
writes run in boxes inside it. File tools enforce the same policy within the agent.
The outer box gives its agent write access to the project's process directory
and an empty private folder in place of the shared shell-snapshot cache. It exposes
the agent socket and a read-only executable made from the server's running image.
Its commands see process output read-only and cannot reach the agent socket or
the agent's processes. With the sandbox disabled, the agent is a plain child;
its files, processes and network have the operator's ordinary authority.

## Execution sockets

A read-only mount does not stop a process from connecting to a Unix socket, and
some services run any command for whoever connects with your uid or group:
`systemd-run --user` through the session bus, a container or VM engine, a
terminal multiplexer, a display server that accepts keystrokes. So the global
section opens with denies of their standard locations:

```
/run/user                  every user's runtime directory: systemd --user, the session bus,
                           rootless Podman and Docker, Wayland, audio, the gpg and ssh agents
/var/run/docker.sock       Docker
/run/podman                rootful Podman
/run/libvirt               libvirt
/var/lib/lxd               LXD
/var/snap/lxd/common/lxd   LXD from the snap
/var/lib/incus             Incus
/var/snap/multipass/common/multipass_socket   Multipass
/run/screen, /run/screens, ~/.screen   GNU screen, by distribution and version
/tmp/.X11-unix             X11
/tmp/tmux-<uid>            tmux; coagent creates it, as tmux would, so a later server is covered
```

A location that does not exist masks nothing and is checked again at every
launch, so starting Docker later is covered for new commands, not for a process
that was already running, such as an MCP server. Docker's and Multipass's
sockets are masked by their own paths: commands renew their masks at each launch;
the agent's outer mask is renewed before the tree's next run when it is idle.

These are defaults, not mandatory masks: a rule naming a masked path or a path
beneath it reopens exactly that. A broader rule does not — `allow: /` or a
writable `/tmp` leaves every mask in place, and covers a reopening rule written
above it again, so put reopening rules after broad ones. The environment is not
touched: `SSH_AUTH_SOCK` or `DBUS_SESSION_BUS_ADDRESS` still name their sockets.
A hidden path fails to connect; an abstract address does not (see below).

The list covers standard locations, not every service. A socket under your home
directory (an IDE daemon, Docker Desktop), a custom `TMUX_TMPDIR` or a
`DOCKER_HOST` path is yours to deny. Sockets with random names in `/tmp` — the
default `ssh-agent` directory `/tmp/ssh-*`, Java's `/tmp/.java_pid<pid>` attach
sockets — cannot be named in a rule; give the agent a fixed path with
`ssh-agent -a`, or deny `/tmp`. The system D-Bus stays reachable because
polkit already refuses to start units for the installed service.

Abstract-namespace sockets are not files at all: they belong to the network
namespace sessions share, and on Linux X11 they are the default. Xorg,
Xtigervnc and Xwayland listen on `@/tmp/.X11-unix/X<n>` as well as the path,
and libxcb tries the abstract one first, so the `/tmp/.X11-unix` mask does not
stop a session that sets `DISPLAY`. Debian and Ubuntu X11 desktops grant
`xhost +si:localuser:$USER`, which lets in any process with your uid without a
cookie, and `~/.Xauthority` is readable under the host default; either way a
session can type into your windows. A session bus started by `dbus-launch`
(`unix:abstract=…`) is reachable the same way. To close X11, start the X server
with `-nolisten local`, run `xhost -si:localuser:$USER` and add
`deny: ~/.Xauthority`, or do not run one on the daemon's host. Landlock ABI 6
on a 6.12+ kernel could close abstract sockets in coagent later.

## Grammar

```yaml
sandbox:
  enabled: true              # omitted means enabled; false is the explicit opt-out
  rules:
    - deny: ~/.ssh                    # no private key is readable, under any filename
    - allow: ~/.ssh/known_hosts       # host verification is not a credential
    - allow: ~/.ssh/config
    - deny: ~/.aws
    - deny: ~/.coagent                # the daemon's own secrets and session store
    - allow: ~/.cache
      mode: rw
    - allow: ~/go/pkg/mod
      mode: rw
  projects:
    /home/example/projects/service:
      rules:
        - allow: /run/example/agent.sock
```

- Exactly one of `allow` or `deny` per rule.
- `mode` applies only to `allow` and defaults to `ro`.
- Paths are absolute or start with `~/`. There is no environment-variable
  expansion: a variable is a value coagent would have to capture and trust, while
  the path is something you already know. Write it out, or use `~/`. A `..` component is refused.
- Paths and project keys resolve to canonical absolute paths before use;
  two project keys naming the same directory are rejected, including symlink aliases.
- A read-only `allow` can reopen reads after a `deny` or revoke writes from an
  earlier writable grant. With only the implicit host read-only default,
  `allow: ~/.ssh/config` adds no authority.
- A writable `allow` covers the filesystem it names, not other filesystems
  mounted beneath it (a bind of a data directory, a separate partition, a
  tmpfs, a container volume). Each stays read-only until a later `mode: rw`
  rule names that mount; for a mount inside a project, put that rule in the
  project's own `rules`, because the project's writable default comes after
  every global rule.
- An effective `deny` target must exist. A read-only exception beneath a writable
  grant must also exist. Missing targets fail policy compilation or process
  preparation; they are never silently skipped or created as deny placeholders.
- A denied directory becomes an empty directory inside the sandbox; a denied
  file reads as empty. It is a mount, not a deletion — the host objects are
  untouched.

## Giving the use without giving the secret

A private SSH key is not read in order to be used — it is used to *sign* —
and `ssh-agent` already separates those two rights. So `deny: ~/.ssh` keeps
every key unreadable while `git push` over SSH keeps working: the sandbox
reaches the agent socket, the agent signs outside the sandbox, and no key
material ever enters it. What ssh still needs from `~/.ssh` is host
verification and host aliases, neither of which is a credential — hence the
`known_hosts` and `config` carve-outs above.

An agent in the runtime directory (gpg-agent's `S.gpg-agent.ssh`, a desktop
keyring, systemd's `ssh-agent.socket`) is behind the execution-socket mask, so
`git push` over SSH and SSH-signed commits stop working until you allow the
agent's socket by its exact path, as in the starting block below. That rule lets
a session sign as you wherever the key is accepted, an sshd on the same host
included, and add keys to the agent or remove them (`ssh-add`, `ssh-add -D`).

A read-only mount does not prevent connecting to a Unix socket. Filesystem
permissions on the socket still apply, and access to it grants use of the
service behind it. If an earlier deny hides its directory, allow the socket's
actual absolute path after that deny; making its whole directory writable is
unnecessary.

Where a credential has no agent, there is no such split. A bearer token in a
file — a `gh` token, `~/.git-credentials`, an `~/.npmrc` auth line — is either
readable or it is not, so denying it means the tool that needs it stops
working. That is a judgement the operator makes; there is no clever answer
here.

## What the boundary is and is not

- It is an **integrity** boundary, not confidentiality. With no rules, a
  session reads every file the daemon's user can read — including the
  operator's keys, coagent's own secrets and every session's history. Add
  `deny: ~/.coagent` to keep those keys and history outside both boxes; that rule
  makes the wall hold them. Writes are confined to the project and the agent's
  own artifacts.
- A replaced mounted folder, file or socket, including a read-only carve-out,
  can keep its previous binding until the tree's next run. The server replaces its agent once
  no other run, background process or operator read holds it busy.
- Replacing one hidden file by rename can expose the new file to the agent
  until that replacement. Commands get fresh masks at every launch. Hide the
  containing folder when that gap matters.
- It hides the standard execution sockets, not every socket: abstract-namespace
  sockets stay reachable, and sockets in other places do unless you deny them.
- There is **no network boundary**. The LAN, host services and the public
  internet are all reachable. The built-in web fetch and REST search tools
  refuse link-local and cloud-metadata addresses at dial time, but that is a
  property of those tools, not of the sandbox, and Bash does not inherit it.
- An operator who wants a real boundary runs the whole daemon inside a
  container or VM they built. That is a deployment decision.

## Requirements

The sandbox needs `bwrap` (Bubblewrap) and nested unprivileged user namespaces.
Startup checks an allowed write, a refused write and a nested sandbox; refusal
stops the daemon, and a configuration edit that enables it is rolled back.
With `sandbox.enabled: false`, no sandbox probe runs.

Ubuntu hosts that restrict unprivileged user namespaces need an administrator
to allow them:

```bash
sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
```

Ubuntu 25.04 and newer also load the AppArmor profile `bwrap-userns-restrict`,
which prevents an agent from starting its commands' boxes. Disable that profile
when it is installed, using the same setup as CI:

```bash
sudo mkdir -p /etc/apparmor.d/disable
sudo ln -sf /etc/apparmor.d/bwrap-userns-restrict /etc/apparmor.d/disable/
sudo apparmor_parser -R /etc/apparmor.d/bwrap-userns-restrict
```

No added process capabilities are required.

## A recommended starting block

Coagent ships nothing — this is a suggestion to copy into `config.yaml` and
adjust, not a default that exists without it. Keep deny entries only for paths
that exist on your machine; a missing deny target prevents sandbox startup.

```yaml
sandbox:
  rules:
    - deny: ~/.ssh                    # no private key readable under any filename
    - allow: ~/.ssh/known_hosts       # host verification, not a credential
    - allow: ~/.ssh/config            # host aliases, not a credential
    # For git push and signing, allow the path your $SSH_AUTH_SOCK names (gpg-agent's shown);
    # the socket also lets a session add or remove agent keys (ssh-add, ssh-add -D).
    - allow: /run/user/1000/gnupg/S.gpg-agent.ssh
    - deny: ~/.gnupg                  # signing/decryption keys
    - deny: ~/.aws                    # cloud credentials
    - deny: ~/.kube                   # cluster credentials
    - deny: ~/.config/gcloud          # cloud credentials
    - deny: ~/.netrc                  # plaintext host credentials
    - deny: ~/.git-credentials        # plaintext Git bearer tokens
    - deny: ~/.npmrc                  # may hold a registry auth token
    - deny: ~/.coagent                # the daemon's own secrets and session store
    - allow: ~/.cache                 # toolchains expect their cache writable
      mode: rw
    - allow: ~/go/pkg/mod             # Go module cache
      mode: rw
    - allow: ~/.npm                   # npm cache
      mode: rw
    - allow: ~/.cargo                 # Cargo registry and build cache
      mode: rw
```
