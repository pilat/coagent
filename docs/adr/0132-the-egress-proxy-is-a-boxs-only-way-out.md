# ADR-0132: The egress proxy is a box's only way out, and real secrets stay behind it

- **Status:** Accepted
- **Date:** 2026-12-27
- **Amended by:** [ADR-0134](0134-the-box-start-makes-the-trust-bundle-and-git-reads-one-file.md) — box startup builds the trust bundle; Git settings live in one system file below repository settings
- **Amended by:** [ADR-0150](0150-a-boxs-ssh-ends-on-the-server-which-uses-the-machines-own.md) — the egress proxy also hands SSH connections to named machines to the server's own SSH end
- **Amends:** [ADR-0127](0127-coagent-splits-into-a-server-and-one-agent-per-session-tree.md) — an MCP server in a box gets virtual keys, not the operator's secrets
- **Amends:** [ADR-0128](0128-the-agent-protocol-is-coagent-agent-v1-over-connectrpc.md) — the tree token also opens the egress socket, and MCP variables carry virtual keys
- **Amends:** [ADR-0004](0004-mcp-registry-in-sqlite.md) — `${VAR}` in an MCP server's definition resolves to a virtual key, and a secret missing from `box.secrets` leaves the server out

## Context

[ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) gives each project a container that sees the project's folder or the Git
working tree that holds it, the shared Git directory if that lies elsewhere, the project's process directory and the server's runtime
directory, and nothing else of the host's files. Two things would still make that boundary dishonest. With an open network a box reaches the
operator's LAN and host services. And a session needs credentials to push, while everything in a box can read whatever is in it.

The owner decided on 2026-12-27 that a box's only way out is a proxy, and that a real secret does not enter a box: it holds
**virtual keys**, which the server exchanges on the way out. The server can keep that promise for the secrets it knows, those
registered from its configuration and secrets file.

Tried in the design session as root, without keeping the output, in a container with no network card and a proxy behind a bound socket: `apt`,
git over HTTPS, `curl`, `mise` with a Node install, and `npm` worked unchanged. The stage that builds the proxy repeats this with the
operator's id and `sudo`.

## Decision

**The only way out.** A box has no network card. Each agent listens on a loopback port of its own, because the agents of a project share
one loopback, and passes each connection to the server's **egress socket**, where it introduces itself with its tree token. The proxy
variables of its commands point at that port, so programs need neither the token nor the socket. The **egress proxy** on the server resolves names
and connects.
- It carries plain HTTP and tunnels for any public host. HTTPS passes through unopened.
- It refuses loopback, private, link-local, overlay and cloud metadata addresses, the server machine's own addresses, public ones included,
  and the networks that machine is directly attached to. It checks the resolved address and connects to that same address, so a name cannot
  point a box at the operator's network.
- `webfetch` goes through it too.

**Virtual keys.** `box.secrets` maps a name from the secrets file to the only hosts it may be sent to. The set of keys is granted to a
project's box and can change during the box's life; for now every box gets every name listed there, and a change takes effect with a tree's
next agent. Each agent gets a random virtual key per name, as an environment variable of that name. The proxy accepts it only together
with that agent's tree token, and only while that agent lives.
- For a listed host the proxy ends TLS, replaces the virtual key in request headers, HTTP Basic credentials included, and
  makes its own verified HTTPS request to that same host. No other host's traffic is opened.
- A request whose `Host` is not the tunnel's host is refused. The proxy never follows a redirect; it goes back to the client.
- The real value is never sent over plain HTTP, never to an unlisted host, and never written to a log.
- The proxy ends TLS with a certificate authority the server makes at each start and keeps in memory. The agent adds it to
  the trust bundle that the box's environment variables name. No agent outlives its server, so none holds an old one.

**Git.** For each listed host, git in the box is configured through environment variables: it sends the virtual key as
its password, and an SSH address of that host is rewritten to HTTPS. The operator's global Git name and mail address
are passed along so that commits work.

**MCP servers.** The server resolves their environment variables as today, but against virtual keys. A server that names a secret missing
from `box.secrets`, or whose definition holds a registered secret as plain text, is skipped with a logged warning, as with an
undefined variable. The list of servers that an agent can read shows a registered secret in a command or its arguments masked,
disabled servers included.

**Placement.** `internal/egress` is a new server package that owns the proxy, the virtual keys and the certificate authority.
No existing owner fits: `agentserver` serves the agent protocol and opens no outbound connection, `websearch` and `llm`
each make their own typed requests for the agent and never carry a box's bytes. What is reused is their rule, that a key is used where it
lives, and the tree token as identity. Web search refuses only link-local and metadata addresses and keeps that
rule, because the server makes those requests and a search server on the LAN is legitimate. The proxy's rule is stricter. Both read an address the
same way, so that reading and the metadata list move to a small shared package, `internal/netguard`. The relay in the box belongs to `internal/agentclient`, which already
owns the way to the server.

## Consequences

- "What leaves a box over the network" has one answer and one place to change it, with one exception: model calls and web searches, which
  the server makes for an agent with content that the box chose, do not pass the proxy, and a search server on the LAN is reachable that
  way. An allowlist of hosts would be one check there; it is not built.
- A token that someone typed into an MCP server's definition, and that is in no configuration or secrets file, reaches the box as
  it is. The server cannot recognise it.
- A registered secret written literally in the global context file, a skill, a subagent definition or the hook settings crosses to the box
  as it is. Only the definitions of MCP servers are checked.
- A real secret that a session's stored history or process output already holds reaches the box with them, because the agent reads both as
  they are stored. So does one that [ADR-0128](0128-the-agent-protocol-is-coagent-agent-v1-over-connectrpc.md) lists as still visible in a
  configuration document.
- A box can still send its work to any public host. The proxy sees the host's name, not the content.
- A virtual key can be used for everything the real one permits on its hosts. A narrow token is still the
  operator's job.
- A listed host that repeats request headers in its answer would show the real key to the box. The operator chooses the hosts.
- **What a user notices.** Programs that ignore proxy settings have no network: SSH to an unlisted host, a remote Postgres, `ping`, anything over
  UDP.
- **What does not work on a listed host.** Programs that pin certificates or bring their own trust store, clients that need HTTP/2,
  and services that want the key in the address or the body.
- An MCP server that ignores proxy settings, or checks the form of its key, does not work.
- A self-hosted service on a private address cannot be reached from a box, listed or not.
- A command can use the relay port, and with the token the virtual keys, of another tree of the same project. Both carry the project's own set of keys.
- Token and virtual key together also work from another project's box that learns them, while their agent lives.
- During a turn a human opened with `/config`, a command holding the tree token can edit the configuration as the model can, and so add a host to
  `box.secrets`. The proxy then sends the real value there. Accepted: the human opened the turn, and the edit posts its receipt.
- The server becomes a carrier of untrusted traffic. The proxy parses only request heads, and bodies stream through.

## Alternatives Considered

- **An open network, with the proxy only for hosts that need a secret.** Simpler for tools, but the box reaches the LAN and host services
  unless coagent also writes firewall rules, and nothing sees what leaves.
- **Only hosts on the operator's list.** Every first package install would fail. It can be added later in the same place.
- **No TLS ending: git rewritten to a local address and `gh` to a socket.** No certificate authority, but every other tool, and
  every MCP server with a secret, stays without credentials.
- **The `goproxy` library.** It saves about 200 lines and leaves us the rules that matter, for a new module dependency.
- **`iron-proxy` as a second program.** It does the job, but keys per box mean rewriting its file and reloading, and it is a young project and a second
  process to supervise.
- **A credential helper that asks the server.** The real token would sit in the memory of a process in the box.
