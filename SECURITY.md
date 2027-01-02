# Security policy

## Supported versions

Security fixes target the latest released version and the current `main` branch.
Before the first release, only `main` is supported.

## Report a vulnerability privately

Do not open a public issue for a suspected vulnerability. Use GitHub's private
security-advisory form:

<https://github.com/pilat/coagent/security/advisories/new>

Include the affected version or commit, impact, reproduction steps and any known
mitigation. Please avoid accessing data that is not yours and allow maintainers
time to investigate before public disclosure.

Repository owners must enable GitHub private vulnerability reporting before the
first public release. If the private form is unavailable, do not publish exploit
details; open a minimal issue asking maintainers to enable the private channel.

Every session runs in its project's Docker box, with the project and its process directory writable, a private home volume and a read-only runtime directory.
Agents inherit none of the server's environment variables; the egress proxy permits HTTP requests and tunnels to public hosts only, refusing private, local, metadata and overlay addresses, the server's own addresses and attached networks, but a box can send its work to any public host and use host Unix sockets in the project's folder.
Every box can act over SSH as the operator's configured account on each machine named in `box.ssh`, including private machines. The operator's SSH credentials stay on the server. List only machines that cannot log in to coagent's own. [ADR-0150](docs/adr/0150-a-boxs-ssh-ends-on-the-server-which-uses-the-machines-own.md)
Names in `box.secrets` reach boxes as virtual keys, exchanged for real values only in HTTPS headers to their listed hosts on port 443 while the agent lives; a virtual key can do everything its real credential permits on those hosts, so use scoped credentials.
The box reserves its own environment names, and overrides client trust only when hosts are listed; the runtime Git file carries the operator's public name and email unchanged, with repository settings taking precedence.
Project credentials and `.env` files remain readable, and commands can change hooks and scripts later run on the host; `sudo` is root on mounted project files too.
Trees of one project share files, processes and tree tokens; captured output, uploads and sent copies can be changed from the box.
A container shares the host's kernel, and the service user's Docker access gives root-equivalent host authority; this is a single-operator system.
See [project boxes](docs/box.md), [ADR-0131](docs/adr/0131-agents-run-in-one-docker-box-per-project.md), [ADR-0132](docs/adr/0132-the-egress-proxy-is-a-boxs-only-way-out.md) and [ADR-0133](docs/adr/0133-a-box-shows-only-the-projects-own-folder.md) for the boundary and its limits.
