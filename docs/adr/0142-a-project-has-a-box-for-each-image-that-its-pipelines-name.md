# ADR-0142: A project has a box for each image that its pipelines name

- **Status:** Accepted
- **Date:** 2026-12-30
- **Amends:** [ADR-0131](0131-agents-run-in-one-docker-box-per-project.md) — one container per project and image, sharing the project's home volume; `box.image` selects the default
- **Amends:** [ADR-0140](0140-the-operators-client-changes-the-configuration.md) — the client calls the setting Default image

## Context

A pipeline document can name an image. Projects need different tools for different
pipelines without discarding the tools or logins that their sessions already use.
Existing boxes must survive a server update without recreation or a changed shape.
Pipelines are stored as documents; this decision prepares boxes without launching work.

## Decision

A project has at most one default box for sessions and pipelines naming no image,
and at most one box per image name written by its pipelines. A box is made when
first needed or by Create box. Names are exact identities: `node:22`
and `docker.io/library/node:22` select different boxes. Explicitly naming the
default image selects a separate box: the default may change while an existing
default container keeps its earlier image until Recreate.

The default container and the shared home volume retain
`coagent-<home>-<project id>`. The home component is the first eight hex digits of
the coagent home path's SHA-256. A named container adds the first eight hex digits
of its image name's SHA-256. `coagent.image` records the full name and must agree
with the selected box before entry or removal, so a suffix collision is refused.
Listing accepts only names matching the home, project and full image label.
The default image label is empty; a missing label remains valid for older boxes.
Creation writes even an empty label, overriding labels inherited from an image,
outside the arguments used to compute `coagent.shape`.

All boxes mount the project's one home volume. The operator can remove home files
only with the last box: another container mounting the volume, whoever made it,
refuses the act before any removal. Missing-folder cleanup and replacement of a
volume belonging to an earlier folder remove all containers mounting it that
carry this home's label; foreign containers and volumes remain protected.
Recreate and Remove concern only agents in the selected box. Recovery of a lost
agent whose image is unknown blocks every box of its project.

Every image receives the same mounts, network confinement, user, capabilities,
limits and preparation. Image names pass `config.CheckBoxImage` before use.
Preparation requires Bash and a usable util-linux `setpriv`; it preserves the
image's PATH in `/etc/profile.d/00-coagent-path.sh` before later profile files
and the home's profile. Root refuses links on every path it writes.

A box remains when no pipeline names its image. The operator removes it when
it is no longer needed; removing a pipeline never removes its box automatically.

## Consequences

- Docker fetches images on the server outside the egress proxy and uses the
  service user's registry logins. Only the operator introduces a new image.
- Every additional box costs another container, with no limit on concurrent
  boxes. The shared project folder and home remain one trust domain.
- Programs in the shared home may need libraries absent from another image;
  home profiles can override image tools, and process-id locks do not identify
  processes in a different container. File locks still share one kernel.
- Installed system packages stay in their container; home tools, caches and
  logins are shared. Agents' shell snapshots retain their random directories.
- Existing default containers keep their name, volume and shape. A named box
  becomes old when its name identifies another local image; Recreate uses that
  image without refreshing a remote tag.
- The local API identifies boxes by project and `for_image`; its configuration
  and listings call the default setting `default_box_image`. The YAML key stays
  `box.image`. The client shows one row per box and preserves written names.

## Alternatives Considered

- **A box per pipeline:** duplicates containers when pipelines name the same
  image and separates installations unnecessarily.
- **A box per run or block:** discards useful installations and makes container
  preparation part of every execution.
- **A home per image:** loses shared logins, caches and home-installed tools in
  every new image, despite belonging to one project and trust domain.
- **Resolve equivalent image references:** requires Docker or a reference parser
  to save a container. Written names give a stable identity without resolution.
