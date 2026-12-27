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
Agents inherit none of the server's environment variables; commands have no network yet, but can use host Unix sockets in the project's folder.
Project credentials and `.env` files remain readable, and commands can change hooks and scripts later run on the host; `sudo` is root on mounted project files too.
Trees of one project share files, processes and tree tokens; captured output, uploads and sent copies can be changed from the box.
A container shares the host's kernel, and the service user's Docker access gives root-equivalent host authority; this is a single-operator system.
See [project boxes](docs/box.md), [ADR-0131](docs/adr/0131-agents-run-in-one-docker-box-per-project.md) and [ADR-0133](docs/adr/0133-a-box-shows-only-the-projects-own-folder.md) for the boundary and its limits.
