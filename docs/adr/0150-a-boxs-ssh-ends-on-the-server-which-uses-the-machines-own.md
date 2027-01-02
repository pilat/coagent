# ADR-0150: A box's SSH ends on the server, which uses the machine's own ssh

- **Status:** Accepted
- **Date:** 2027-01-02
- **Amends:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — the boxes of every project can use SSH to the machines that the operator names, private ones included
- **Amends:** [ADR-0132](0132-the-egress-proxy-is-a-boxs-only-way-out.md) — the egress proxy also hands SSH connections to named machines to the server's own SSH end

## Context

Agents and command blocks have to work on machines that the operator reaches with SSH. A box has no route to a private address and holds no key, and it
must not get one. A virtual key does not help: an SSH key is never sent, it signs something that belongs to one connection, so there is no text to
exchange on the way out. What carries over from [ADR-0132](0132-the-egress-proxy-is-a-boxs-only-way-out.md) is the idea of ending the protocol on
the server and making the real connection from there.

## Decision

**`box.ssh` is a list of names,** as the operator types them after `ssh` on the server's machine. Every box may use every name, as with
`box.secrets`. If names are ever limited to projects, an entry may then be a mapping beside the plain names, so written files stay valid.

**The box's `ssh` talks to the server.** At each start a box gets a client configuration with one entry per name: a hidden mode of the server's
executable as `ProxyCommand`, and the server's public host key, which is new at each server start. That mode asks the egress proxy for `ssh://name:port` through the
tree's relay. The request is a kind of its own, so a listed name changes nothing about tunnels to a host that is called the same. The connection was
opened with a living tree's token, so the SSH server asks for no login.

**The server makes the real connection with the machine's own `ssh`,** one process per session: a command, a shell or sftp. The operator's settings, keys,
agents, jump hosts and known hosts apply as they are. Options on the command line take out what does not belong on the listed machine, not its jump
hosts: questions, unknown host keys, updates of `known_hosts`, Kerberos delegation, shared connections, forwarding, local commands and escape
characters.

**What a box chose never becomes an option of that `ssh`.** The name comes from the configuration. The command is one argument behind `--`, and a command that
begins with `-` is refused, because OpenSSH before 8.2 may read options behind the name all the same.

**User and port are the ones of the operator's settings,** read with `ssh -G` at the server's start. The server passes the values it read, so a later
edit applies only after a restart. Others are refused: another port can be another machine behind one address.

**A session ends with its connection.** The server kills the process group of its `ssh` when the channel, the connection or the tree ends; exceptions are
named under Consequences. Stopping a box ends its trees. Before exiting or replacing itself, the server waits for the processes within its shutdown deadline.

**Placement.** `internal/boxssh` is a new package that owns the SSH server, the names and the `ssh` processes, and may start programs. `internal/egress`
admits trees and only hands the connection over. The SSH protocol comes from `golang.org/x/crypto/ssh`, a new direct dependency.

## Consequences

**Kept:**
- The operator's private keys, passphrases and authentication signatures stay out of boxes, `coagent.v1` and coagent's Go process. The box verifies a signature from coagent's separate, ephemeral host key.
- Everything a box dials itself still reaches public hosts only. The refusal of private addresses has no exception: the machine's `ssh` connects, not the box.

**Moved:** a box that may use a name can act as that account on that machine, private ones included. A misled agent there can delete data, read what the
account reads and go on from there. coagent filters no commands.

- The rules for an unknown host key and a `LocalCommand` apply to the listed machine; a jump host follows its own `~/.ssh/config` settings.
- A name that leads to coagent's own machine, or to one that can log in to it, opens the host to every box. coagent cannot detect that.
- `~/.ssh/config`, or a file it includes, inside a project's folder would let a box run programs on the host.
- During a turn a human opened with `/config` the model can add a name, as it can add a secret's host.
- The server parses SSH from untrusted programs and sees the sessions in clear.
- At most 64 sessions are open at a time, which bounds processes and ordinary buffers, not a program that crafts packets to exhaust memory.
- Every command is a login of its own, and copies are encrypted twice within the service's processor limit.
- Keys that need a passphrase or a touch, and passwords, fail at once; the box is told what the operator has to provide.
- A silent remote command without a terminal outlives a stop on the other machine, as after any broken SSH connection.
- Three programs of the operator's settings can outlive their session, until they end by themselves or the service stops: an `ssh` whose
  `ForkAfterAuthentication` was added while the server runs, a jump host's shared connection, and a `ProxyCommand` that leaves the process group.
- Programs with an SSH library of their own, and images without OpenSSH's client, cannot use the names.

## Alternatives Considered

- **An SSH agent in the box that signs for named hosts only.** Port forwarding and heavy copies would work, but a signature enters the box, the
  address rule needs an exception, and the filter that binds a signature to a host is ours to get right.
- **The real connection made in Go.** One connection for many sessions, but the operator's settings, keys, agents and jump hosts would have to be rebuilt, and
  the key would be in coagent's memory.
- **The machine's shared connection (`ControlMaster`) mounted into the box.** Almost no code, and its protocol lets the box open listeners and
  connections on the host.
- **A tool or a block that runs a command on a named machine.** No SSH server, but `scp`, `rsync`, Git and Ansible would not work.
- **A tunnel to port 22 of a listed name as the signal.** It would take tunnels that already work away from a public host listed in `box.ssh`.
