# ADR-0134: The box start makes the trust bundle and Git reads one file

- **Status:** Accepted
- **Date:** 2026-12-28
- **Amends:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — the runtime directory gains the public egress certificate and Git settings; existing container creation arguments stay unchanged
- **Amends:** [ADR-0132](0132-the-egress-proxy-is-a-boxs-only-way-out.md) — box preparation builds the trust bundle and Git reads a system file instead of receiving its identity and host settings as overriding variables

## Context

ADR-0132 assigns the trust bundle to the agent and passes Git settings through
environment variables. Every container already starts with preparation as root,
and a server start stops retained containers before any new agent enters them.
The egress authority is public and shared by every box for that server's life;
only its private keys stay in the server's memory. A bundle per agent therefore
duplicates content and requires cleanup for no additional boundary.

Git settings supplied through `GIT_CONFIG_COUNT` and identity supplied through
`GIT_AUTHOR_*` override a repository's own settings. Passing the operator's
identity that way makes a repository with its own `user.email` commit under the
wrong address. The image's Git settings must also stay available.

## Decision

Only when at least one host is listed in `box.secrets`, every container start
uses `prepare_box.sh` to replace a trust bundle outside the image's authority
store. It puts the server's public egress certificate first, followed by the
image's authorities, so a store without a final newline cannot corrupt their
join. The bundle path participates in the preparation's link check and in the
reserved paths that a project cannot mount. Repeated starts replace the bundle
and never append a second copy.

`SSL_CERT_FILE`, `CURL_CA_BUNDLE` and `REQUESTS_CA_BUNDLE` name the combined bundle.
`NODE_EXTRA_CA_CERTS` names only the public authority because Node adds it to its
own authorities. Git uses `http.sslCAInfo` in its runtime system file, below a
repository's settings, instead of an overriding `GIT_SSL_CAINFO` variable. An
image without the standard authority bundle trusts only listed hosts through
these settings. With no listed hosts, a bundle is neither made nor used and
there is no trust override; clients keep using the image's live authority store.
A retained container may still hold the unused bundle from an earlier start.

The read-only runtime directory always gains `gitconfig` and gains
`egress-ca.pem` when hosts are listed, alongside the existing agent socket,
egress socket, executable and time zone. `internal/egress` supplies the content;
the composition root gives it to `internal/environment` at construction for the
server's whole life. Box preparation writes it beside the time zone without
changing the supplied map. The files carry no credential payload or virtual key;
the operator's public Git identity is preserved unchanged.

`GIT_CONFIG_SYSTEM` always names that Git file. It includes `/etc/gitconfig`,
supplies the operator's global name and email verbatim, and adds a credential
helper and SSH-to-HTTPS rewrites for every listed host. With listed hosts it also
sets `http.sslCAInfo` to the bundle. Helpers name the environment variable rather
than its value, so every agent uses the same file with its own virtual keys. The
first secret by name supplies Git's password when several list one host.
Repository settings retain precedence over this file, including its trust path.

The `sudo` wrapper clears `GIT_CONFIG_SYSTEM` for its command. System writes
therefore go to `/etc/gitconfig`, including from package installation scripts,
and the operator's Git reads them through the include. Git run through `sudo`
does not get the runtime helpers, SSH rewrites or operator identity. When
`SSL_CERT_FILE` names the generated bundle, the wrapper sets `GIT_SSL_CAINFO`
for its command to preserve Git's trust in listed hosts.

The server reads global identity with ordinary includes at startup, outside any
repository. It does not derive identity from conditional includes. The tree
mark, trust variables and proxy variables follow virtual keys in `docker exec`,
so configured names cannot override these server-owned settings.
Names used for the box's home, command lookup, locale, time zone, tree mark,
proxies and trust settings, plus all `GIT_CONFIG*` names, are refused as secret
names. Configuration validation reserves the server-owned settings; a
bidirectional test pins that list to the names set in Docker arguments.

## Consequences

- No per-agent trust files or cleanup are needed. A server restart refreshes the
  authority; the next start of each retained container rebuilds its bundle when
  hosts are listed.
- Authorities added to the image's store are included after the container next
  starts when a generated bundle is in use. Without listed hosts, clients use
  the image's live store. The image's store itself remains unchanged.
- A repository's own name, email, Git rewrite and `http.sslCAInfo` settings may
  override the defaults. Signed commits and the host's SSH keys remain unavailable.
- Changing the secrets file or the operator's global identity requires a server
  restart, as with the server's other credentials.
- The runtime mount and container creation arguments stay unchanged, so retained
  boxes keep their installed tools.

## Alternatives Considered

- **A trust bundle per agent.** The certificate is public and shared, and every
  agent dies with its server. Separate copies add paths, cleanup and concurrent
  preparation without strengthening that boundary.
- **Git settings in variables.** `GIT_CONFIG_COUNT` and `GIT_AUTHOR_*` take
  precedence over repository settings. One system file gives the required lower
  precedence while preserving the image's configuration through an include.
