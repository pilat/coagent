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

`box.image` selects the default image used when no image is named:

```yaml
box:
  image: buildpack-deps:noble-scm
```

An empty or omitted image uses `buildpack-deps:noble-scm`. Changing it does not
replace an existing container. Names starting with `-` or containing whitespace
or control characters, including NUL, are refused.

A pipeline may name its own image. It gets a separate box even when it writes
the default image's name exactly. Image names are identities as written:
`node:22` and `docker.io/library/node:22` name different boxes. Every block uses
the image in its run's starting document, also after edits, removal and restart; an operator can prepare it with
`CreateBox.for_image`. Docker fetches images on the server, outside the egress
proxy, using the service user's registry logins. Only the operator brings a
new image into a project.

On Environments, Change saves the default image to `config.yaml`. Restart
from the bar under the header to use it, then Recreate each project's box for
the default image that should use the change. A box keeps its image until
recreated. Recreating such a box before the restart still uses the old image;
the dialog names both and says so.
Recreate first checks the locally cached image and downloads it only when it is
absent, so a failed download leaves the existing box. It does not refresh a
moved tag such as `:latest`; fetch the intended image on the server first.
Recreate discards the container's filesystem, including installed packages and
files under `/etc`, `/opt` or `/var/lib`. Home files, the project's mounted
folder and captured process output stay.

The image must provide `sh`, `bash`, `git`, `cut`, `grep`, `readlink`, `setpriv`, `sleep`,
`env` and `tzdata`, plus glibc for a self-built server that links to it. The
first start reports a missing `bash`, `cut`, `grep`, `readlink`, `setpriv` or `sleep` by name.
`setpriv` must support util-linux's `--reuid`, `--regid` and `--clear-groups`;
Alpine's BusyBox implementation is refused. Git is checked only when used.
Preparation preserves the image's PATH in `/etc/profile.d/00-coagent-path.sh`,
before later profile files and the home's own profile, so login shells still
find the image's tools. A missing `/etc/profile.d` is created.
Without `tzdata`, a server with a named `TZ` silently schedules in UTC inside
the box. The agent can install other tools through the egress proxy.

## What a box shows

A project has at most one box for the default image and at most one for each
named image. A box is made when first needed or by Create box.
Its boxes share one home volume and the project's folder. Tools installed in
the home can depend on one image's libraries; home profiles can override an
image's tools, and process-id locks in one box do not identify another's processes.
The container runs while at least one agent or command is inside and stops after the last
one leaves. A temporary project's boxes follow the same rules.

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

## Command blocks

Bash, Python and Node blocks run a stored script in their run's box, without an
AI session. The hidden `__coagent_command` mode uses the same box entry, user,
mark, proxy relay, virtual keys and trust as an agent. Its token opens only the
egress proxy; it gives no access to the agent protocol. Scripts and values
travel to the box on standard input, never in host process arguments or environment.
Invoking `__coagent_command` by hand, inside a box or on the host, runs the script
with the caller's own rights; its relay needs a valid token, and the invocation tells the server nothing.

Scripts run verbatim. Values arrive only as environment variables:
`COAGENT_INPUT_<NAME>`, `COAGENT_BLOCK_<NAME>`,
`COAGENT_BLOCK_<NAME>_ERRORS` and `COAGENT_BLOCK_<NAME>_STATUS`.
Names are uppercase with other characters replaced by `_`. There is no `_LOG`
variable. NUL bytes are removed from values because a process environment
cannot contain them; other text is preserved. Missing values are empty.
Bash gets the agent's captured shell functions and exported variables; Python
and Node get exported variables only. The first Bash line has the same alias
limitation as an agent's Bash command: aliases are available from the second line.

Exit 0 succeeds; another exit fails, with its status. A missing interpreter or
lost Docker execution fails with a reason and no exit status. Stop waits for marked
processes within its caller's context. RunAgain waits for cancelled commands before
starting replacements, bounded by its caller's context. A RunAgain between the
stop being stored and its programs being cancelled does not wait for those programs.
A shutdown ends the
program but leaves an interrupted block running in the ledger; the next start
fails it as `interrupted by a restart of the server`, without running it again.
A program whose own end was observed keeps its actual result. A process that
clears its environment can escape the mark until the box stops, as for agents.
On a signal or configuration restart, service ending is announced before shutdown.
From then on no command is handed to its box, successors of a real end included.
Boot fails them as interrupted even though they never began; only an operator's RunAgain retries
them, as after a crash between commit and program start. A command whose box is already being
prepared can still start before the shutdown reaches it, and is interrupted like a running one.
If Docker does not answer startup cleanup after a crash, the block is failed as
interrupted while its old program may continue until that box is entered or
stopped again.

A registered value written in two parts with a pause can show its first part in
live output until the rest is written, as with background processes.

The default image has Bash and Python; Node is not guaranteed. A Node pipeline
can name `image: "node:22-bookworm"`, which also provides Bash. Without `node`
on PATH its block fails with `find node in the project's box: executable not found: node`.
Install tools from a session or Bash block, which has a network relay.
Packages installed with `sudo apt-get` stay in that image's container and are
lost on Recreate or Remove. Installing under HOME keeps tools in the project's
shared home volume across boxes and recreation. Put toolchain activation in
`~/.bash_profile` with a default version, so the login shell finds it; an `nvm`
function itself is unavailable to Python and Node blocks. Home binaries must
be compatible with each image that uses them.

There is no block time limit; use `timeout 10m ...` or Stop. The current Restart
dialog lists sessions and does not name working command blocks. A crash between
the launch commit and program start still reports that command as interrupted.
Programs in one project can read each other's environment and tokens.
A Python or Node script near 64 KiB with a third of its characters single quotes
fails to start with `argument list too long`.

## Skills

Global and marketplace folder skills bring `SKILL.md` and their supporting
files from the server. Activation through `/skill`, the `skill` tool or a
skill-seeded `task` copies them into
`<project process directory>/skill-files/<name>-<digest>/` inside the box. The
skill's envelope names the absolute folder; relative paths in its instructions
start there. Listing skills writes nothing. A single-file skill has no folder
to copy; project skills use the files already in the project.

| Limit | What happens when it is reached |
| --- | --- |
| 2 MB per file | An oversized supporting file is skipped; an oversized skill document or subagent definition is left out. Reads stop at the limit even if the file grows. |
| 8 MB and 500 entries per skill, including directories | Walking stops and the envelope says which files were omitted. The document counts toward the byte limit. |
| 16 MB across the instruction sources in one bundle | Context, settings, skill texts, supporting files and subagent definitions share one total, including names and JSON overhead. Files go before texts. If texts alone do not fit, whole sources are omitted: marketplace before global, skills before subagents within each scope, lowest precedence first. Context and settings stay. File omissions appear only in the envelope; whole-source omissions are logged. Trimming while reading can leave earlier files omitted after space is freed; within-limit sets lose nothing. |

Within one folder, sources are read in name order; what follows the limit stays out.
A project's own skills or agents folder is read up to the same 16 MB.

A project's own skill or subagent definition over 2 MB is left out too.
A copied folder skill whose name exceeds about 238 characters cannot be activated.

Among a skill folder's supporting files, hidden files and folders such as `.env`,
`.git` and `.venv`, links, pipes, sockets and devices are skipped by name with a
reason in the envelope. A global skill may be reached through one operator-placed
link: either `~/.coagent/skills`
itself or one entry inside it. The target must name the folder's real path;
another link anywhere along that path is refused. Every global folder skill's
`SKILL.md` must be a plain file, whether or not its folder is linked.
Unreadable or vanished supporting entries are skipped as "cannot be read"; the skill stays.
Supporting names with control characters are skipped and quoted in the omission reason.

The digest covers the document and every copied path and byte. A changed
document or script gets another folder, leaving earlier versions untouched.
Each activation replaces every copied file by rename with mode `0500`, restoring
copies that commands changed; all copies are executable and have no write bit.
Old versions remain in the process directory. MCP skills keep their separate,
verified copies fetched on demand.
Marketplace single-file skill and subagent aliases, and folder aliases inside
a clone, remain supported. Skill and subagent names beginning with a dot are
still discovered; the hidden-file rule applies to supporting files.

## Global files

The server reads the global context file, skills, subagent definitions,
`settings.json` and, for `config_read` and `config_edit`, `config.yaml`. Each may
be one link in `~/.coagent` that names the file's real path; a second link is
refused because a box may have placed it. The coagent home itself is resolved
before applying this rule. For fallback context files only a link such as
`~/.claude` itself is followed, not one inside that folder. The server log names
each file it leaves out. Never link `config.yaml` or the secrets file into a
project: its box could then choose who gets your secrets.

- An input behind two links is omitted; link directly to its real path.
- A global folder skill with a linked `SKILL.md` is omitted; make the document a plain file.
- A linked fallback context file is skipped; use `ln -s /absolute/path/to/real-file ~/.coagent/AGENTS.md`.
- Refused `settings.json` leaves sessions without global hooks, including guards; fix its link.
- Inputs over 2 MB or nonregular files are omitted; reduce the file or use a regular one.
- A `config.yaml` behind two links is refused by `config_read`, `config_edit`, web provisioning writes and rollback; link it directly to the real path.

## The network

The box has no network card. Each agent's loopback relay passes connections to
`/run/coagent/egress.sock`, where the server admits its tree token and proxies
HTTP requests and tunnels to public hosts. Unlisted HTTPS passes through unopened.
For hosts listed in `box.secrets` on port 443, the proxy ends TLS and makes its
own verified HTTPS request to exchange virtual keys in headers.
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
uploads. Idle upstream connections are shared, including for listed hosts, and
may remain for up to two minutes after an agent ends; proxy shutdown closes them.
Upstream TLS handshakes have a ten-second timeout. Request and response headers are limited to 128 KiB;
bodies keep streaming without a size limit. `websearch` runs on the server and
can still reach a search server on the operator's LAN.
Refusals name the requested host and explain the rule without exposing resolved
addresses. `webfetch` preserves the first line of the proxy's 403, 502, 421 or 405 explanation.

Programs that ignore the variables have no network, including
`ping`, UDP clients and the JVM. Without settings of its own, `ssh` reaches only the names of [`box.ssh`](#ssh); Maven and Gradle
need their own proxy settings. Older Node versions may ignore
`NODE_USE_ENV_PROXY`. A host Unix socket inside the project's folder remains
reachable.

## SSH

`box.ssh` lists names that programs in every box may use with `ssh`, `scp`, `sftp`, `rsync`, Git over SSH and tools built on them:

```yaml
box:
  ssh: [nas, git.example.org]
```

A name is what you type after `ssh` on coagent's machine, such as a `Host` in `~/.ssh/config`, a DNS name or an IPv4 address.
Leave off the user, port and patterns. The web client's **SSH names** page adds and removes names and shows the user and port
found at startup, or why boxes cannot use a name. The bar names changes that wait for a restart. Order and repeated names have no effect.
The box's `ssh` connects to the server,
which runs the machine's own `ssh` as the service user. The machine uses its own keys, jump hosts and known hosts.
To check a name, run the following as the service user on the server's machine.

```sh
env -u SSH_AUTH_SOCK ssh -o BatchMode=yes -o StrictHostKeyChecking=yes -o ControlPath=none nas true
```

`Permission denied` or `Host key verification failed` means boxes cannot use the name. A Git host may print its own message after authenticating.

A box's names are in `/etc/ssh/ssh_config.d/00-coagent.conf`. Every box start replaces the file, or removes it when `box.ssh` is empty; put your own
settings in another file.

- **Host key**. Connect once by hand on the machine to accept it. The server requires a known key for the listed machine. A jump host follows its own `~/.ssh/config` settings, including for an unknown host key and a `LocalCommand`.
- **Key with a passphrase**. Load it in an agent that runs without your login session. Name its socket for the host in
  `~/.ssh/config`, such as `IdentityAgent /home/me/.ssh/agent.sock`. Passwords and keys that want a touch do not work.
- **User and port** come from the SSH settings at the server's start. Restart after changing either value. Explicit addresses such as `git@host` and `ssh://git@host:2222` must match those settings.
  For Git hosts, set `User git` there. A name that `ssh -G` cannot explain is logged as `name_left_out`.
- **Session limits**. The box connection carries commands, shells and SFTP. Port, agent and X11 forwarding, `-J`, `-W`, environment variables and terminal sizes are unsupported. Configure a listed name's `ProxyJump` on the machine.
- **Image**. It needs OpenSSH's client and an `/etc/ssh/ssh_config` that includes `/etc/ssh/ssh_config.d/*.conf`, as Debian, Ubuntu and the default image have.
  Programs with an SSH library of their own do not find the names.

A box that may use a name can do everything its account can do there, and go on from there. Use an account of its own, and never list
coagent's own machine or one that can log in to it: that opens the host to the box. Keep `~/.ssh/config` and what it includes out of project folders, because a box
could write a command there that runs on the host.

Each command is a login of its own. When the box or its tree stops, the server ends its `ssh` at once. The other machine then ends a command with a
terminal, or one that reads or writes; a silent one without a terminal runs on, as after any broken connection. On the server, a program that the
operator's SSH settings put in the background can run on. At most 64 sessions are open at a time.
The server logs `opened` with the name, the project, and the root or the run.

## Secrets

After upgrading, an MCP server that references a name outside `box.secrets` is
skipped. List each credential's name and hosts in `~/.coagent/config.yaml`, keep
its real value in the secrets file, and restart the server:

```yaml
box:
  secrets:
    GITHUB_TOKEN: [github.com, api.github.com, uploads.github.com]
```

On Secrets, Add secret offers usable names from the server's secrets file and
asks only for allowed hosts. Edit changes the hosts; Remove takes the name out
of the saved configuration. Changes wait for a restart, marked on their rows
and named in the bar under the header. A removed entry stays visible while in
use; Keep it restores its hosts in use. Discard changes in the bar takes back
all settings saved since the last start, including hand edits.
To replace a value, change its line in `~/.coagent/secrets` on the server and
run `coagent restart` there. A value change alone creates no pending setting.
The Secrets page has no field for entering or displaying a secret's value.

Images, secret names and hosts are shown as written in configuration views and
box and secret listings. An operator's token can read a credential written into
one of those settings and can already send a secret to a host of its choice.
There is no API field or form for reading or writing a secrets-file entry's value.

Every box gets every listed name as an environment variable whose value starts
with `coagent-virtual-`. A new agent gets new virtual keys. The real value stays
on the server; only the egress proxy puts it into an outgoing HTTPS request
header to one of that secret's hosts on port 443. Basic authentication's decoded
username and password are included in this exchange. Sending the virtual key to
another host, over plain HTTP or on another port sends it unchanged. It grants
nothing there. The proxy refuses private addresses even for listed hosts.

Names must be environment-variable names already present in the secrets file.
Names used for the box's home, command lookup, locale, time zone, tree mark,
proxies and trust settings, plus every name beginning with `GIT_CONFIG`, are
reserved for the box and cannot be secret names.
Values must meet the minimum length of 8, contain no control characters, and
differ from provider, manager and web-search credentials. Each entry needs at
least one plain lower-case DNS name: no scheme, port, path, wildcard or address.
Invalid entries fail startup, `config_edit` and client saves. The candidate
names offered by Add secret pass the same name and value checks that a box
secret must pass. Their validation reason, `problem`
and Docker diagnostics pass the existing `config_edit` masking.

Git uses a credential helper for each listed host and rewrites both
`git@host:repository` and `ssh://git@host/repository` to HTTPS. For GitHub, list
`github.com` for Git, `api.github.com` for API calls and `uploads.github.com` for
uploads. `gh` works with `GH_TOKEN` or `GITHUB_TOKEN` under the same name in
`box.secrets`; use the variable normally. If several secrets list one host, Git
uses the first by name. Other programs choose the variable they use.

The operator's global Git name and email are read at server startup, including
ordinary includes. Conditional includes do not contribute identity. The runtime
Git file preserves this public identity unchanged, includes the image's
`/etc/gitconfig` and ranks below a repository's settings, so a local `user.email`
wins. It is always selected by `GIT_CONFIG_SYSTEM`, even with no listed hosts.
A project's own `insteadOf` rule may also win. Signing keys and the host's SSH
credentials remain outside the box; [SSH](#ssh) works without them.

`sudo` clears `GIT_CONFIG_SYSTEM` for the command it runs. System Git writes,
including `sudo git config --system` and package installation scripts, therefore
update `/etc/gitconfig`; ordinary Git reads those settings through the include.
Git run through `sudo` has no runtime credential helpers, SSH rewrites or
operator identity. When `SSL_CERT_FILE` names coagent's bundle, the wrapper sets
`GIT_SSL_CAINFO` for its command so Git still trusts listed hosts.

MCP environment references such as `${GITHUB_TOKEN}` resolve against the calling
tree's virtual keys. A definition with an unknown name, or a registered secret
written literally in its name, command, arguments or environment, is skipped;
other servers still start. Look for `mcp_server_skipped` in the server log and
the hint about `box.secrets`. Listings mask registered secrets in names, commands,
arguments and environment names, including disabled servers. A credential used outside HTTPS
headers, or by an MCP server that ignores proxy settings or validates the key's
format itself, cannot use this exchange.

At server startup, the server hands box preparation the Git settings and, only
when at least one host is listed, the public certificate to write into the
runtime directory. For listed hosts, every container start builds
`/usr/local/share/coagent-ca-bundle.crt` with the server's public certificate
first, followed by the image's `/etc/ssl/certs/ca-certificates.crt`. Preparation
replaces the bundle rather than appending to it, and leaves the image's store
unchanged. `SSL_CERT_FILE`, `CURL_CA_BUNDLE` and `REQUESTS_CA_BUNDLE` name this
bundle; `NODE_EXTRA_CA_CERTS` names just the public authority. Git reads the
bundle through `http.sslCAInfo` in its runtime system file, so a repository's
own value wins. Ordinary agent commands receive no `GIT_SSL_CAINFO` override.
A custom image without `/etc/ssl/certs/ca-certificates.crt` trusts only listed
hosts through these settings. Authorities added to the image's store appear in
the bundle after the next container start. With no listed hosts, preparation
writes no bundle and sets no trust variables; clients keep using the image's
live authority store. Startup removes the previous runtime certificate before
writing the new files, so removing all listed hosts and restarting restores
these trust settings for retained boxes too.

Listed hosts use HTTP/1.1. Clients that pin certificates, use their own trust
store (such as the JVM), require HTTP/2, or put credentials in the URL or body do
not work with the exchange. A different `Host`, an absolute target or a nested
`CONNECT` inside a listed tunnel receives 421; `TRACE` receives 405. Redirects go
back to the client without being followed. `Forwarded` and
`X-Forwarded-For/Host/Proto` headers supplied by programs are removed.

A virtual key permits everything its real credential permits on the listed
hosts; choose narrow permissions. A listed host that echoes request headers can
show the real value in its response. Virtual keys are visible in the server's
process list but need their agent's tree token and stop working when that agent
ends. Trees in one box can read each other's tokens and keys. A turn a human
opened with `/config` can change `box.secrets`, including adding hosts.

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

Use the admin client's Environments page or a project's Environment tab to
create, stop, recreate and remove its boxes. Environments and `ListBoxes` show the same
boxes by registered project. Each row is one box. Copy the first 12 characters
of its container id from either page. The API returns the full id.
Search by name, folder or image and filter by Running,
Old image or No box. Create box starts it once to check the image, then stops
it. A refused first start removes the container and keeps its home volume.

Stop ends the box's runs first, then stops the sessions still working there
and sends its remaining agents away. The client lists the work it found before
asking for confirmation. The container, home volume and project files stay.
The next agent or command starts the box again. Recreate and Remove still
refuse a box with work inside.

Recreate and Remove first send that box's idle agents away. Working runs, running
background processes or open reads in it refuse the act; an unrecovered agent
blocks every box of its project until recovery finishes;
stop that work and try again. A sleeping run may wake in a new box. Each dialog
lists what is lost and what stays. Recreate and Remove discard the container's
filesystem, including installed packages and files written under `/etc`,
`/opt` or `/var/lib`. Remove with home files also loses caches, tools, shell
history and logins in its home, and asks for a tick. The project's mounted
folder and captured process output stay.

Only the box's own container with this coagent home's label is removed.
Before removing anything with home files, the server also checks that the
volume has both this home's `coagent.home` and this project's `coagent.folder`
labels. A wrong or missing label refuses the act and keeps even the container.
Home removal is also refused before anything is removed while any other
container mounts the volume, including a container made outside coagent.
Remove the other boxes first; home files go with the last box only.
Success means no container with that name remains, and, for Remove with home
files, no volume with that name remains either. A foreign or unlabelled object
is kept and the refusal names what remains.

Home files retained after removing a box are not listed while it has no box;
create one again to remove both together.

A restored backup may have the expected volume name but the wrong ownership
labels. The refusal names that volume and both expected values:

| Label | Expected value |
| --- | --- |
| `coagent.home` | This server's coagent home directory |
| `coagent.folder` | The registered project's absolute folder |

Inspect the restored data before changing ownership. Restore it into a volume
created with those labels, or select the correctly labelled volume from the
restore; do not make a foreign volume appear to belong to this project.
Creating an existing volume name again does not repair its labels. Preparation
refuses it rather than starting a container on that volume.

Ownership checks, container lookup and local image inspection have a
30-second timeout. Image downloads still last until they finish or their
caller cancels; removal has its existing 30-second bound.

For inspection or manual recovery, use Docker's own commands; select the container and volume belonging to the
intended coagent home and project.

The default container and the home volume keep the name
`coagent-<home>-<project id>`. A named image's container adds `-` and the first
eight hex digits of the SHA-256 of its written name. Its `coagent.image` label
holds the full name; the default box's label is empty, or absent on an older box.
A box remains after no pipeline names its image. Remove it when it is no longer needed.
For a named box, Old image means its name now identifies another local image;
Recreate uses that local image without refreshing the tag.

```sh
docker ps -a --filter label=coagent.home
docker volume ls --filter label=coagent.home
docker exec -it <name> bash
docker rm -f <name>
docker volume rm <name>
```

An interactive shell works while a session keeps the container running.
Removing the container discards its filesystem; removing the volume also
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
the folder keep the box. Every container of this home mounting the volume goes first, then the volume; a
failure is logged and a later start can finish the removal. A folder on an
unmounted disk counts as gone. Removal loses installed tools and the box's home,
never project files or the project's process directory.

An unresponsive network mount can hang a server start while it inspects project folders.
