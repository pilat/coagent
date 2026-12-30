# ADR-0140: The operator's client changes the configuration by typed acts, and a restart applies them

- **Status:** Accepted
- **Date:** 2026-12-29
- **Amended by:** [ADR-0142](0142-a-project-has-a-box-for-each-image-that-its-pipelines-name.md) — the image setting is called Default image and boxes are selected by project and image
- **Amends:** [ADR-0137](0137-the-web-client-is-an-admin-client-on-mantine.md) — the client writes, and may list the names of the secrets file's entries; [ADR-0093](0093-one-turn-grants-and-config-apply-live-in-the-process.md) — a failed start returns to the configuration that last started

## Context

`config.yaml` was changed by hand or by a model's `config_edit`, which replaces the whole document and restarts the
server when its run ends. The owner wants to change images, secrets, providers and models in the admin client. The
browser must not hold the document: it can contain literal credentials. A restart cuts off the step of every working
run, and an operator usually changes several things at once, sometimes by mistake.

## Decision

- **A client sends one typed act** and the revision of the file it was made for. The server edits the file's text in
  that one section, validates the result as a start would and commits it through the existing backup and marker.
- **Saving and restarting are two acts.** A saved change waits until the operator applies it, or until any other
  restart. The server says what waits, by comparing the file with the configuration it uses.
- **What waits can be discarded.** The file returns to the exact text the server started with; hand edits go too.
- **Nothing is reloaded live.**
- **A failed start returns to the configuration the server last started with,** kept as `config.yaml.booted`, not to
  the file before the last write. The refused file is kept as `config.yaml.refused`, and the client names what it lost.
- **Settings are served as written.** Images, names, hosts, addresses, account paths, catalog names, model ids and
  tags are returned unchanged in saved, in-use, pending and refused views and in box and secret listings. If an
  operator writes a credential into one of those settings, the operator's token reads it back; this is accepted.
- **A provider's key is a name.** Only a whole `${NAME}` reference is returned, as the name. A key written into
  `config.yaml` itself is reported as a fact without its text, and every edit keeps it until a name replaces it.
- **No field or form reads or writes a secrets-file entry's value.** The client stores none.
- **Free text uses the existing masking.** Refusals, `problem` and Docker diagnostics pass the unchanged
  `config_edit` `maskRefusal`; their validation reasons remain available to the operator.
- **Readable invalid files remain an answer.** Invalid YAML or dotenv syntax keeps `problem`, the revision and
  the available in-use view. Unreadable files are `Unavailable`. Discard still validates against the secrets file.
- **Only an operator may call this.** An operator could already let a run change hosts with `/config`; whoever holds an
  operator's token decides where a secret is sent. A well-formed call with an app token gets `PermissionDenied`; missing or unrecognized
  bearer tokens, including a box's tree token, get `Unauthenticated` as on every other local API call.

## Consequences

- Comments and layout outside the changed section survive; inside retained sections comments survive and blank
  lines do not. Removing the last key of `box:` drops the section and its attached comments.
- Between a save and the restart the file and the running server differ, and every page that shows such a setting has
  to say which of the two it shows.
- A failed start and a discard take back everything since the last start, hand edits included. The text stays beside
  the file: refused, or in a timestamped backup.
- A new kind of change needs an edit function, a field of the act, a kind of difference and a form.
- The model's whole-document configuration tools retain their existing read, validation and refusal behavior.
- New names a box or a provider can pick are filtered with the check their save uses. Keeping a provider's
  current reference name skips that check in saves and connection tests, so existing short keys keep working.
- A save of providers or models asks the catalogs first, as a start would, so a mistyped model id is refused before
  the restart that would fail on it.
- An edit that would also change another provider or model through a YAML anchor is refused, not resolved.
- A connection test sends no completion, follows the run's URL assembly and never repeats the provider's text;
  Google's token request accepts only service-account files and shares the check's time limit.
- The wire revision is plain SHA-256 of the file bytes.

## Alternatives Considered

- **The whole document in the browser.** One call and no edit functions, but credentials would have to be hidden and
  restored through a browser, and a stale tab would undo other changes.
- **Restart at every save.** No waiting state, but each small edit would cut off all working runs.
- **Reloading each part live.** The image, the proxy's secrets and the models have different owners that read them once;
  each would need its own protocol for work in progress.
- **Letting the client compare the two configurations.** Less code on the server, but a difference in a field that is
  not shown would stay unseen.
- **Re-encoding the whole file.** Less code, and the operator's layout would be lost at the first click.
- **A separate store for what the client sets.** Two sources of truth for one setting.
