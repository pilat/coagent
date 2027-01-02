# ADR-0131: Agents run in one Docker box per project, and the host box goes

- **Status:** Accepted
- **Date:** 2026-12-27
- **Amended by:** [ADR-0133](0133-a-box-shows-only-the-projects-own-folder.md) — only the project's own folder is mounted; a path through a link is refused; mounts are compared after every start; a tree that cannot be searched for ends its whole box
- **Amended by:** [ADR-0134](0134-the-box-start-makes-the-trust-bundle-and-git-reads-one-file.md) — the runtime directory also holds the public egress certificate and Git settings; box startup builds the trust bundle and Git reads one system file
- **Amended by:** [ADR-0142](0142-a-project-has-a-box-for-each-image-that-its-pipelines-name.md) — a container per project and image, with one shared home volume; `box.image` is the default
- **Amended by:** [ADR-0144](0144-a-command-block-runs-in-the-box-without-a-session-or-an-agent.md) — commands share box entry and ending without creating an agent
- **Amended by:** [ADR-0150](0150-a-boxs-ssh-ends-on-the-server-which-uses-the-machines-own.md) — the boxes of every project can use SSH to the machines that the operator names, private ones included
- **Supersedes:** [ADR-0063](0063-explicit-filesystem-boundary.md) (project confinement), [ADR-0121](0121-the-sandbox-hides-the-hosts-execution-sockets.md) (execution-socket masks), [ADR-0051](0051-nestable-bubblewrap-in-rootless-namespaces.md) (nested Bubblewrap), [ADR-0040](0040-gwt-forks-a-worktree-off-the-remote-default-branch.md) (`/gwt` worktrees)
- **Amends:** [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) — agents run in a container instead of on the host; the trees of one project share a box; the agent gets none of the server's environment variables; a folder replaced on the host is seen once the container has restarted; the server no longer creates worktrees
- **Amends:** [ADR-0128](0128-the-agent-protocol-is-coagent-agent-v1-over-connectrpc.md) — the agent socket is mounted into boxes and not masked from commands; the attach deadline starts when the agent has been started; the tree's facts carry no sandbox
- **Amends:** [ADR-0062](0062-linux-only-supported-runtime.md) — the process boundary is a container, not Bubblewrap, and there is no opt-out; Linux stays the only platform
- **Amends:** [ADR-0072](0072-flat-chat-with-a-focus.md) — there is no `/gwt` command that creates and focuses a session
- **Amends:** [ADR-0097](0097-orchestrator-mode-is-a-human-granted-capability-on-an-ordinary-root.md) — a spawned session can no longer ask for a fresh worktree
- **Amends:** [ADR-0108](0108-an-app-acts-with-delegated-authority.md) — an app's project scope covers the listed folders only, not worktrees made from them
- **Amends:** [ADR-0111](0111-operator-hooks-follow-the-claude-code-command-contract.md) — hook commands run in the box, so a global hook that is a host script fails to start
- **Amends:** [ADR-0112](0112-mcp-skills-load-like-disk-skills-from-verified-copies.md) — commands in the box can change the stored copies
- **Amends:** [ADR-0117](0117-the-local-api-serves-read-projections-of-a-root-tree.md) — `sandbox_enabled` is always false
- **Amends:** [ADR-0120](0120-coagent-web-provisions-the-browser-client.md) — the web-token directory is not in a box, so nothing masks it
- **Amends:** [ADR-0124](0124-every-registered-project-is-listed-by-its-directory.md) — a worktree's folder is listed like any other project
- **Amends:** [ADR-0125](0125-input-files.md) — a path an operator names is looked up in the box; commands in the box can change uploaded files
- **Amends:** [ADR-0126](0126-sent-files.md) — `send_file` opens what the box can read; commands in the box can change the kept copy
- **Amends:** [ADR-0130](0130-marketplace-git-runs-outside-the-sandbox.md) — the server uses no Bubblewrap at all

## Context

[ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) put a wall between the server and the
agent, but its first box is the operator's machine under Bubblewrap ([ADR-0063](0063-explicit-filesystem-boundary.md)). The
host stays readable there, commands share its network, and what is safe depends on rules the operator has to write.

On 2026-12-27 the owner decided:
- the Docker box is the only box, and the host box is removed rather than kept as a default;
- the project's own folder is mounted into it, not cloned or copied;
- a box belongs to a project, and every session tree of the project works in it;
- coagent stops creating worktrees.

Bubblewrap did not start in a default container when tried; it needed the engine's own protections switched off. Measured at `5a9da694` on Docker 29.1.3:
- The user id inside decides whether a mounted folder stays usable for its owner:

| In the box | Files on the host | The operator's own `git commit` afterwards | `apt` |
|---|---|---|---|
| root | root's | fails | works |
| the operator's id | the operator's | works | fails |
| the operator's id plus a setuid-root helper | the operator's | works | works |

- Killing the client of `docker exec` leaves what it started running.
- A stopped container starts in about 0.3 seconds, and entering it takes about 0.2.

## Decision

**One kind of box.** Every agent runs in a Docker container. There is no setting for the kind and no way to run an agent
on the host. When Docker cannot be reached, the session reports an error. `box.image` names another image.

**One box per project.** A project has one container and one volume, both named and labelled by the project's id and the coagent
home, so two installations never touch each other's boxes. This needs no session attribute and no migration. Sessions created earlier
run in their project's box. A temporary project has its own.

**What is mounted.** The complete list:

| Mount | Access | Why |
|---|---|---|
| The Git working tree that holds the project, at its own absolute path; for a folder outside Git, the folder | read-write | the project |
| The shared Git directory, if it lies outside that tree | read-write | Git in a worktree or a submodule |
| The project's process directory under the coagent home | read-write | process output, uploaded and sent files keep their paths and outlive the box |
| One runtime directory: the agent socket, the egress socket, a copy of the server's binary, the server's time zone | read-only | the way to the server |
| The box volume, at the path of the server's `HOME` | read-write | caches and what the agent installs under its home |

- Paths are the same inside and outside, so projects, memory, MCP scope, app rights and stored file references keep their identity.
- To find the working tree the server asks Git one question in the project's folder: an exception to ADR-0127's rule on
  what the server may open.
- **Git's answer is not trusted**, because a box can write the repository's settings. The tree must be the project's folder or a folder
  above it, and `core.worktree` is ignored. A Git directory outside the tree is mounted only if its own record points back to this tree.
  Anything else is an error, and nothing is mounted. So a repository made with a separate Git directory that holds no such record is
  refused.
- A project does not start, and says why, if the working tree or the shared Git directory, with links resolved, contains the coagent home, or lies
  inside it anywhere but under its folders for projects and worktrees. The home folder is one such case, also when it is a repository around the project. The mount
  would hand over coagent's own secrets.
- A project also does not start, and says why, if a component of its path is a link that lies inside a tree the server has ever mounted into
  a box. A command could otherwise replace the project's folder, or one above it, with a link, and any host folder it names would be mounted
  at the next start. For this the server keeps a list of the trees it has mounted in a file of its own, outside every box, and the list
  outlives containers and volumes. A link anywhere else, such as a linked projects folder above the mounted tree, still works.
- coagent never mounts the Docker socket itself; one that lies inside a mounted folder is in the box with it. There is no network card; the
  [egress proxy](0132-the-egress-proxy-is-a-boxs-only-way-out.md) is the only way to the network for what runs in a box.

**The container.**
- The server drives Docker through the `docker` command line tool.
- The main process is idle and runs under Docker's own init, which collects orphaned processes.
- The image is Ubuntu with git, curl, certificate authorities and `setpriv`. The agent installs everything else, and what it
  installs stays for the project's other sessions.
- The agent and its commands run with the operator's user and group id. A small setuid-root `sudo` in the box makes package installs work,
  and the prompt tells the model so. `no-new-privileges` is therefore off. Root in the box has only the seven capabilities that
  package managers and ending processes need: CHOWN, DAC_OVERRIDE, FOWNER, FSETID, KILL, SETGID, SETUID. The engine's default seccomp
  and AppArmor profiles stay on.
- The container has its own memory and process limit, because the service's limits do not cover it.
- The agent gets none of the server's environment variables, only the few that a box needs.
- Git in a box is configured through environment variables, as in ADR-0132, not to prune worktree records by itself: worktrees outside the
  mounted tree look deleted there.

**Agents in a box.** One agent per session tree stays. A box holds several at once.
- The server enters the container with `docker exec` as the operator, hands over the tree token on standard input and relays
  standard error.
- **Ending a tree.** Every process of a tree inherits a mark in its environment. To end a tree the server kills every process that
  carries its mark, whoever its parent is, once as the operator and once as root, and reports the agent gone only when neither finds one. The container
  and the project's other trees go on.
  The process guardians keep ending an agent's commands when it dies.
- `/stop` also ends the preparation of a box: an image being pulled, or a container starting.

**The executable.** At its start the server copies its own running image, not a file looked up by path, into the runtime
directory and replaces the old copy in one rename. The directory is mounted, not the file, so an existing container
gets the current build and finds the current sockets.

**Lifetime.**

| Event | Agents | Container | Volume |
|---|---|---|---|
| `/stop`, `/kill`, `/clear`, an idle agent | that tree's agent ends | stops when no agent is left | stays |
| Server restart, configuration change | all end | stopped before any tree recovers | stays |
| Machine reboot | ended | starts again with the next agent | stays |
| A server start finds the project's folder gone | | removed | removed |
| The operator removes it with Docker's own commands | end | created again with the next agent | created again, empty |

A folder that was replaced on the host is mounted anew when the container next starts. The server restarts the container for it before an activation if
no other tree of the project is busy, ending idle agents for that.

Removing a box loses installed tools and the box's home. Project files, process output, uploads and sent files are on the host. A folder on
a disk that is not mounted when the server starts counts as gone.

**Confinement inside.** The container is the boundary. Commands and file tools run plainly: the sandbox rules, the per-command Bubblewrap,
the masks and the compiled policy are removed with their packages. What stays in the file tools is what was never sandbox policy: project
instructions, skills, subagent definitions and hook settings may not lead out of the project through a link, only regular files are opened,
and a file is not overwritten unread. A `sandbox:` section left in the configuration is ignored with a logged warning.

**Skills.** The text of global and marketplace skills crosses as today. The agent copies their other files into the project's process
directory, inside the box, because their host folders are not there. The server writes no file into a directory that a box can write.

**Tool resources.** This rule of ADR-0063 stands on its own now: an agent keeps each session's shell snapshots and MCP clients across
activations, apart from every other session's, and MCP catalogs live with their clients. They are reused only while the work directory and the
configuration of the MCP servers stay the same; a newly captured shell environment restarts the MCP servers, and a kept catalog is refreshed
before it is used.

**Worktrees.** coagent no longer creates them. `/gwt`, the server's worktree creation and an orchestrator's worktree option are removed.
- A project whose folder is a worktree made earlier is an ordinary project with its own box, listed under its own name. Nothing deletes its folder.
- `coagent.v1` keeps its worktree fields. A `CreateSession` that names a worktree is refused; the fields that describe one stay empty.
- An app reaches such a project only if its folder is listed in the app's `projects`.
- A `worktrees_root` left in the configuration is ignored with a logged warning.

**Rights of the server.** The service user must be able to use Docker, usually through the `docker` group. That group equals root
on the host, and it is the operator's choice. systemd gives the service its user's groups when it starts, so after joining the group `coagent
restart` is needed. `coagent install` changes nothing.

**Placement.** `internal/environment` owns the box: preparing it, starting an agent in it, telling the agent the server's
address, ending a tree in it, and removing it. It keeps the contract `environment.Agent`: an agent is reported gone only when nothing of its tree
is found with its mark.

**Tests.** The ordinary suites run the agent in-process. Turns, kills and freezes run against a hand-written `docker` program
that lives in test files. What such a program cannot show runs against a real engine under the `integration` tag: what a box can see, a server killed while its agent is
frozen, a project folder replaced or missing.

## If a VM becomes the box

The mark, the token at launch, commands without Bubblewrap, the missing network card and everything in ADR-0132 hold. The
mounts, `docker exec` and the commands that stop and remove a box are Docker's own and would be replaced. The agent
therefore takes the server's address from its box and never assumes a path.

## Consequences

**What a session can no longer do,** accepted by the owner:
- reach databases and services on localhost or the LAN;
- serve a page from the box to the host's browser;
- use the host's Chrome with its profile and logins;
- use SSH remotes on hosts that have no virtual key, or sign commits;
- run a global hook that is a script on the host. A blocking one then lets the action through, unless its settings say otherwise;
- open a host file outside the project by its path. It has to be uploaded or put into the project;
- use host folders and caches opened by sandbox rules, shell aliases and exported variables, and the operator's installed tools. The agent installs
  its own, once per project.

Found after the owner accepted that list:
- use Docker from a session, or run a program that has to create user namespaces of its own, as Bubblewrap does.

**What the mounted folder lets through,** accepted:
- `.env` and other ignored files are in the box, and so are credentials in the repository's own Git settings, such as a password in a remote's
  address. The server cannot take them out of a mounted folder.
- A box can change `.git/hooks`, `.git/config` and build scripts, which the operator later runs on the host. Sessions can do this today.
- `sudo` in a box is root on the mounted folders too. A command can read files there that the operator's id cannot, and leave root's files
  and setuid programs, which run as root on the host for whoever starts them. Root's files break the operator's own Git, as the table above
  shows.
- `git worktree prune` in a box removes the records of worktrees that the box cannot see. A worktree that a session makes outside the
  mounted tree exists only in the container; the host gets its record without its files.
- A Unix socket that a program on the host keeps inside a mounted folder can be used from the box, past the proxy: a development server's,
  a database's, or a Docker socket put there. Sessions can do this today.
- A project inside a larger repository can write the rest of that repository. So can a submodule, or a repository nested in another, once a
  box has removed its `.git`: Git then answers with the outer repository.
- While another tree of the project is busy, an activation after the folder was replaced still works on the old one, and what it writes there is lost.

**Between the trees of one project,** accepted: a command can read another tree's token, signal its processes and change its files. The token is
worth nothing where the server's sockets are not mounted; another project's box that learns it can use it while its agent lives. Parallel sessions over one repository edit one folder.

**Other limits.**
- A process whose mark cannot be read outlives its tree until the container stops: one that cleared its environment, or one that `sudo` started and that then
  switched to a third account, such as a database service. The tree counts as ended although it still runs.
- The agent runs as the operator and cannot end a command that was started with `sudo`. Such a command outlives its timeout and
  `cancel_process`, and runs on until its tree ends.
- With the token a command can do what its own tree may. During a turn a human opened with `/config` that includes registering an MCP server, which then
  runs in the project's box, or in every box if it is global.
- A sent file is checked for registered secrets when it is sent. A command can change the kept copy afterwards, and also captured process
  output, uploads, and the stored attachments and skill files of MCP servers.
- A changed `box.image` applies to a box created after the change.
- An orchestrator still reaches sessions of other projects. The box confines files and processes, not what sessions may tell each other.
- A container shares the host's kernel. An operator can make another runtime Docker's default; coagent has no key for it.

## Alternatives Considered

- **Keeping the host box as the default.** Two confinements to maintain, and the weaker one in daily use.
- **One box per session tree.** Trees would be isolated from each other, but each would install its tools again, and a box would have to move at
  `/clear` and be removed after `/kill`.
- **A clone or a copy of the folder.** It keeps ignored files out and hooks off the host, but work comes back only by `git push`, and uncommitted
  edits stay behind.
- **Root in the box.** The operator's own Git fails on the files it leaves. **Handing the files back when the box stops** leaves it broken until then.
- **User-namespace remapping or an id-mapped mount.** The first is a setting of the whole engine. The `docker` command offers no option for the second.
- **The agent as the container's main process.** It ends everything with the agent, which a box shared by several trees must not do.
- **Ending a tree by its process groups alone.** A command that starts its own session escapes them.
- **A Go client module for Docker.** A new direct dependency to replace a handful of command lines.
- **A micro-VM first.** Considered on 2026-12-27; the owner kept Docker.
