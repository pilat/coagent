# coagent web

The admin client for the `coagent.v1` local API uses Vite, React, TypeScript, Connect-ES and Mantine.
It follows the browser's colour scheme until the top bar sets one. The daemon embeds the production build
and serves it on its loopback listener (`api.listen`). Projects includes the folders of live sessions even
when discovery leaves them out. New project registers a named, existing or temporary folder and opens its Chat tab.
Every project has one chat to build pipelines and steer its runs. The client reuses a known live chat,
including the conversation returned by New project while the session list catches up.
Sessions holds independent and app-created conversations, including earlier conversations cleared from Chat.
They keep their names and dates after ending, and offer a way to the project's chat.

Environments filters running, stopped, old-image and missing boxes, creates, recreates and removes them,
and changes the default image. A project's Environment tab shares its box card and actions. Secrets adds
names from the server's secrets file, edits hosts and removes entries. A removed entry stays visible while
in use, with Keep it. SSH names adds and removes the names of `box.ssh` the same way and shows each one's user and port,
or why boxes cannot use it. Providers has service cards, key-name selection and an access check without a completion.
Google proves only the service account. Models compares configured models with catalog facts and changes
their default, tags and answer limits. An inline key is marked without its value and survives edits until
a name replaces it. Saved settings wait for a restart. The bar below the header offers Restart or Discard changes.

A project's first pipeline starts from Blank pipeline, the unsaved Implement, check, push example,
or a question in the project's chat.
The example leaves Check and Push scripts empty for the operator to fill in. The canvas edits AI, Bash,
Python and Node blocks, their connections, the pipeline's name and image; nothing is stored until Save.
Run starts edits the pipeline's inputs and schedules.
New run fills a saved pipeline's declared inputs and starts the run. If that pipeline changes or is removed,
Start waits while you review the revised form. The run's page shows its stored drawing
with blocks, rounds and paths taken. A script opens its output and an AI block opens its conversation.
After a failure the page explains where it ended. Continue from repeats the block and what follows in the original
run, with its stored pipeline and fresh limits on ways back. Running today's pipeline starts a new run with the previous inputs.

Each Environments row is a box, not a project. A project's default box comes first,
followed by boxes for its pipelines' named images, including a No box row before creation. Used by names
the pipelines linked to each box; the default box also serves standalone sessions and the project's chat.
Use is unknown until pipelines are read.
They share the project's home files;
removing those files is available only with the last box. Default image changes `box.image`.
An act or its refusal keeps its box's row visible even if the container has gone.
Closing the refusal drops a missing named row; Create box can retry its exact image.

## Prerequisites

- Node 22.21.1 and pnpm 11.24.0 (`mise install` at the repo root provides both).
- `buf` on PATH, only for `pnpm gen`.

## Commands

```sh
make web                         # from the repo root: frozen install, typecheck, build into internal/webui/dist/client
make web build                   # the same, then a coagent binary that embeds it

cd web
pnpm install --frozen-lockfile --ignore-scripts # exact versions from pnpm-lock.yaml
pnpm gen                         # regenerate src/gen from ../api/coagent/v1/coagent.proto
pnpm dev                         # http://127.0.0.1:8888 (strict port); COAGENT_WEB_HOST=0.0.0.0 for the LAN
pnpm build                       # typecheck, then the production bundle in ../internal/webui/dist/client
pnpm typecheck
pnpm test                        # unit tests (vitest)
```

`src/gen` is committed so a build does not need `buf`; rerun `pnpm gen` after any proto change. `make web.gen.check` at the repo root, also run in CI, fails when `src/gen` differs from what `pnpm gen` writes. A binary built without `make web` answers every page request with a notice that it has no web client.

## Dependencies

Every version is pinned exactly (`saveExact`), the lockfile is committed, and `pnpm-workspace.yaml` sets `minimumReleaseAge: 20160` (minutes, 14 days) with `minimumReleaseAgeStrict: true`: no version younger than 14 days can be resolved into the lockfile, and resolution fails instead of falling back. Do not add `minimumReleaseAgeExclude`. No dependency lifecycle script is allowed or needed. The Geist fonts are self-hosted from `@fontsource-variable/*`; the page loads nothing from another host.

`@mantine/core` and `@mantine/hooks` are pinned to 9.9.1. The one icon set is `@tabler/icons-react` 3.58.0 (MIT), bundled as inline SVG. Vite writes the bundled dependencies' licences to `licenses.md`, which is embedded with the client and includes both Geist fonts.

`@xyflow/react` 13.1.0 (MIT) supplies the pipeline canvas, zoom and keyboard selection. Its base CSS is imported;
the client draws all cards, controls and lines from its tokens. `pipeline/Canvas.tsx` sets the library's
`proOptions.hideAttribution`, so every canvas omits the makers' link while the build retains its licence.
Layout and connection routes are ours: absent positions receive deterministic places without moving stored
positions, and lines go around cards with ways back beside them. A way back uses the server's all-paths rule,
independently of whether a connection has a limit. The editor enables dragging, connecting and deleting on
this canvas; given no edits, it allows selection and zoom only.
At the client's default places, label rectangles cover no card or other label. Straight routes keep their
preferred label places and otherwise use a lane beyond the cards and earlier labels in that band.
All labels are drawn above every line. If neither side has a clear line, the shorter route is used.
In a crowded drawing placed by hand (cards almost edge to edge, or neighbours on both sides at staggered heights)
a line can pass behind a card; move the block.
Thirty blocks fit at a small zoom; their names become readable by zooming in. A row of about twenty long conditions is wider than the smallest zoom shows. There is no picture export.

A pipeline is edited as plain data: the canvas receives drawing positions separately from the document,
so changing a name does not store a position where none was set. Undo covers structural changes, typed
fields and Discard; what is typed in one stay in a field is one step. Save clears its history.
Leaving with changes asks once. A save carries its revision;
after another tab's change the operator can load that version or keep editing and replace it on the next Save.
Removing a pipeline asks first and leaves its existing runs and their snapshots intact.
Remove… stands in a stored pipeline's page header and in each row of the pipeline tables.
After a block or connection is removed, focus goes to the block that led into it, or to Run starts.
A block's name starts with a letter, holds letters, digits, spaces, - and _ up to 40 characters, is not `input` and differs from other names in more than letter case.

- Settings stay beside the drawing, with no separate panel Save; a block's name counts on Enter or blur and rewrites its references.
- What follows adds connections to existing or new blocks by keyboard; a mouse-drawn connection can land anywhere on a card.
- A second connection starts as the opposite of the first outcome or comparison.
- Closing a circle adds a limit of 3 on its asking connection nearest the entry, or on the drawn connection when none asks.
- The server judges saves; the client prevents connections it cannot draw and empty contains tests, and shows refusals at their block, connection or Run starts.

Problems remain under At the last save after an edit and cease to mark the current drawing or fields.
An unknown block kind stays visible with its number; editing it or saving that document requires a newer client.
The Image button opens Run starts: an empty image means the configured default and is sent empty;
suggestions deduplicate the images in pipelines already read, and any typed value can be submitted.
Successful saves and removals refresh the pipeline reads, including a project read by folder, so box usage
and the model removal dialog update without waiting for the periodic read. Polling preserves unsaved drafts.
The canvas names a save from the project's chat and offers Undo when there is an operator version to restore.
Undo saves that document at the current revision. An unsaved draft keeps its edits and shows the stale-draft
choices when an external save arrives. Blocks with explicit positions keep them. A new block without a
position goes below a placed block it follows and uses a free spot.

## Environment variables (dev server)

- `COAGENT_WEB_HOST`: the address the dev server binds. Default `127.0.0.1`. `COAGENT_WEB_HOST=0.0.0.0` serves the page and the proxy on every interface.
- `COAGENT_API`: where the dev server proxies `/coagent.v1.*`. Default `http://127.0.0.1:7878`. Use `unix:/absolute/path/api.sock` for the Unix API socket.
- `COAGENT_WEB_ALLOWED_HOSTS`: comma-separated extra host names the dev server answers to. Default empty. `localhost` and any IP address are always allowed.

## How it connects

The page calls `coagent.v1` on its own origin. Served by the daemon, that origin is the loopback listener itself, which always allows its own origin (`http://<api.listen>` and `http://localhost:<port>`). The page's Content-Security-Policy keeps `script-src 'self'` and gives `style-src 'self'` a fresh nonce per response. Vite writes a placeholder into the page; the handler replaces it and `src/lib/nonce.ts` passes it to Mantine and the Modal's scroll styles. All other responses keep the policy without a nonce. No `data:` URL or other host is allowed. Markdown images in agent output render as links and never load. See [ADR-0137](../docs/adr/0137-the-web-client-is-an-admin-client-on-mantine.md).

`src/lib/route.ts` owns the hash addresses. A project opens on Pipelines, with its editor at
`#/projects/<folder>/pipelines/<id>` and tabs at `/chat`, `/runs`, `/sessions` and `/environment`. The top-level lists are
Projects, Pipelines, Runs, Sessions, Environments, Secrets, SSH names (`#/ssh`), Providers and Models. `#/runs/<id>` opens a pipeline run;
`/block/<name>/<round>` opens a command execution, with the round omitted for the current one.
`#/sessions/<id>` opens a conversation, with `/subagent/<id>`, `/process/<id>` and `/call/<owner>/<id>` opening one of
its views. Chat uses those suffixes beneath `/chat/<session>`. A view address without the current chat's session
number is replaced with the base `/chat` address.
Old session addresses under `#/runs` still work. Empty or unrecognized addresses open Runs. Address parts are
percent-encoded. The list views keep their filter, search, sort and page while the client is open. Back and Forward
restore the scroll position for each entry (`src/lib/place.ts`).

Runs **needs you** for each failed run unseen in this browser since its first use, or a run with an unread reply
to the operator in one of its AI blocks. The mark appears once on the run, even if several blocks need you.
Opening the run marks its failure read. Reading the conversation marks its reply read. A block's reply counts
while the session is in the live list. Sessions counts only standalone sessions whose replies, errors or unsent
messages need the operator. Projects counts each project's chat that needs the operator, with a mark on that
project's Chat tab. The browser tab adds the Runs, Sessions and Projects counts. A standalone session's unread answer survives a
stop notice only when the browser already saw it. The newest output id read and run failure timestamps are
kept in `localStorage` (`src/lib/readMarks.ts` and `src/lib/runLists.ts`).

While the pointer is over a list's rows, the keyboard is used in them, or a row's menu is open, the rows keep their places (`src/ui/useHeldRows.ts`): facts change in place, a run that left the list stays, new ones wait, and the sorted column shows a pause mark if the order would differ. A new search, filter, order or page is drawn at once. Touch hover, leaving the window and hiding the tab release the pointer's hold. Ended lists wait for their first stored-details answer and show a read failure without an empty-list message; live lists do not wait for details.

A `#token=` fragment signs in on load or when pasted into a signed-out tab, and is removed from the address and its history entry. On hash changes while signed in, a token fragment behaves like any other message anchor and cannot replace the stored token.

`ConfigurationService` reads saved settings, settings in use and their semantic differences. The client never
holds the whole configuration document. Each change sends one typed act and the revision captured when its
form or dialog opened; only `Aborted` refreshes that revision while keeping the typed fields. Saving waits,
applying restarts, and discarding restores the exact booted file, including taking back hand edits.
`useConfigurationReads` runs only for a mounted, signed-in client and ends its reads and retries on sign-out.
Restart state and change names live in `sessionStorage` through reloads. A refused restart names the lost
changes and `config.yaml.refused`; its reason stays in the server's log. Invalid saved files with usable secrets
show the in-use settings, the masked problem and Discard changes when a booted copy is available, with no Restart action.
Invalid dotenv syntax keeps known in-use settings and the rollback flag with a problem explaining what failed.
Discard is offered only for changed
config.yaml bytes and refuses until secrets syntax is corrected.

Images, secret names and hosts are shown as written in configuration views and box and secret listings.
No field or form reads or writes a secrets-file entry's value, and the client stores none. Refusals, problems
and Docker diagnostics use the existing server mask used by `config_edit`. Signing out remains available
during a restart; other confirmations wait for the server to return.

A session page follows one conversation. After `/clear`, a page that saw the session live waits for pending sends,
carries failed messages and the unsent draft, and opens the replacement. An already cleared session stays read-only
with a link to its replacement. Ended and resting sessions read stored data automatically. A message wakes a resting
session. Process output and downloading a sent file require an explicit action and can start the project's box.
The conversation stays mounted and inert while a subagent or process is shown, and new output there stays unread.
Chat reads the conversation before asking the box for anything. Life marks and plain notices leave the chat
dormant. A view can open after the first read while the box stays dormant, and stays open when the log is
read again. Typing `/` at the start of the draft asks for commands.
The client replaces the live chat's session address with the project's Chat address and replaces any open
pane's address when clearing the chat.
The chat can send to a working AI block or a standalone session of its project. Its run-end notices link to the run.

On the dev server, Vite proxies `/coagent.v1.*` to the daemon, rewrites `Host` to the daemon's address and drops `Origin` (and `Referer`), so the loopback listener's browser guard passes without touching `api.origins`. Streams are not buffered and have no proxy timeout. The bearer token is never added by the proxy: the page sends it as `Authorization` from the browser.

By default the dev server listens on `127.0.0.1` only. With `COAGENT_WEB_HOST=0.0.0.0` anyone on the LAN can reach the page and the proxy, and the token is the only boundary. That mode is plain HTTP: the operator token crosses the network in clear text on every call, readable by anyone who can observe that traffic.

## Daemon configuration

Run `coagent web`: it adds `api.listen` and an operator client `web` to `~/.coagent/config.yaml` when missing,
keeps the token in `~/.coagent/web/token`, restarts the service if the config changed and prints
`http://<api.listen>/#token=…`. Opening that link signs the page in. `coagent install` does the same.

By hand instead, in `~/.coagent/config.yaml` (see `docs/local-api.md`):

- `api.clients`: at least one entry with `id`, `role` and `token_sha256`. Create it with `coagent token <id>`, which prints the token once and the block to paste. Use `role: operator` for the full UI.
- `api.listen`: a loopback `host:port` literal. The embedded client is served there; the dev server's default `COAGENT_API` points at it too. Not needed with `COAGENT_API=unix:...`, which uses `api.sock` (bound when `api.clients` is non-empty).
- `api.origins`: not needed; the embedded page is same-origin and the proxy sends no `Origin`.

Restart the daemon after editing the config. Open `http://<api.listen>/` and paste the token from `coagent token`.

## Design language

`src/ui/tokens.css` defines scheme-dependent surface, text, accent and state colours, shadows, and shared surface and control radii. `src/theme.ts` defines the two ten-step dark and violet palettes, spacing, font sizes and radius scale, and maps Mantine's surface and text variables to the tokens. Default primary buttons and the menu's count use the theme's violet palette, separately from the scheme's accent tokens. Some fixed radii remain in component styles, including tags in `src/ui/values.module.css` and the count in the same file.

Pages and `src/run` use the pieces in `src/ui` and never Table, Badge, Alert, Drawer, Modal, Loader, Pagination or DataList directly. The themed controls use Mantine directly. See [ADR-0138](../docs/adr/0138-the-admin-client-is-drawn-with-its-own-pieces.md).

Clickable elements use the theme's pointer cursor through the shared UI styles; disabled controls keep the default cursor.

The client is checked in Chrome in CI; row links use positioned cells and do not rely on positioned table rows, which Safari before 27 ignores.

From the repository root, this search must print nothing:

```sh
rg -n -U 'import \{[^}]*\b(Table|Badge|Alert|Drawer|Modal|Loader|Pagination|DataList)\b[^}]*\} from "@mantine/core"' web/src --glob '!web/src/ui/**' --glob '!*.test.tsx'
```

A state picks one tone; its owner keeps the words and state map.

| Tone | Means | States |
| --- | --- | --- |
| `ok`, green | up, or finished well | box Running, Connected, run Succeeded, block and subagent Done, process Running in a live session, process and call Done |
| `busy`, amber, its dot pulses | works now | run and block Running, session Stopping, session and subagent Working, call No result in a live conversation with an active owner, Connecting…, Reconnecting… |
| `attention`, violet | waits for you | session Replied |
| `error`, red | failed | session Not sent and Error, run and block Failed, Exit n, Timed out, Interrupted, output limits, subagent Killed |
| `idle`, grey | at rest | session Idle, Ending, Ended and Scheduled, delegated Error, box and run Stopped, process Running in an inactive session, call No result for an inactive or unlisted owner, Queued, Stopped, Cancelled, unknown |

Rules every page keeps:

1. The brand leads home, the browser tab's title names the page, and the back link names the page you came from.
2. Everything clickable has a pointer, a hover state and the same violet focus ring; everything that leads somewhere is a real link.
3. An action that ends or replaces something asks first, names its target, and keeps its dialog open until the server has answered (`ConfirmDialog`).
4. A button shows that it was pressed until its result is visible; a refusal appears beside the control that caused it.
5. Nothing moves under the pointer: not rows, not panels, not the place in a conversation.
6. A failed read says what could not be read and why and tries again by itself. Runs, Projects, project pages, Environments, Secrets and conversations offer "Try again" (`ReadError`).
7. An empty place says what would be here and offers the next step (`Empty` with `action`).
8. Red means failed or destructive, violet means it needs you; neither is decoration.
9. Text that is cut keeps the part that tells things apart (`FolderPath` loses its start), and its full value is in the title.
10. The page calls a pipeline launch a run and a conversation a session. It says project, box and server. One fact stands in one place.

Configuration and box forms keep these rules too:

1. What is saved but not in use carries the same violet `PendingTag` on the object itself.
2. Something removed but still in use stays visible until the restart, with Keep it.
3. Solid red is for what loses data; permanent home-file removal also needs a tick.
4. A dialog's title is a question naming its object, and Cancel has the focus.
5. Nothing typed is lost without a question, and no poll closes a panel or dialog.
6. A refusal stands on its field or row, says what happened and what to do, and drops internal prefixes.
7. What the client can check or clean itself is not sent to be refused; pasted hosts are cleaned before becoming chips.
8. The last good data stays after a read failure, dimmed and dated, with actions disabled.
9. What can be clicked has a pointer, focus ring and place in the tab order; only rows that open something light up.
10. The same object has the same name, badge, menu and dialog on every page.

| Shared piece | Contract |
| --- | --- |
| `ConfirmDialog` | `title`, `children`, `confirm`, `destructive`, `tick`, `busy`, `blocked`, `error`; Cancel starts focused, and busy blocks every close gesture. |
| `DialogList` | A label and short list for Lost, Stays, Will take effect or Interrupted. |
| `SidePanelForm` | `dirty`, `note` and `footStart` extend the shared form. Dirty close asks in its foot; an outside click does nothing. Busy disables fields and closing; restart blocks saving while fields stay editable. `FormPanel` renders it without owning state. |
| `Empty` | `action` places the primary next step under its text; an empty page draws no duplicate header button. |
| `DataTable` | `rowHref` links within positioned cells, `rowNote` draws a line under a row and `showRow(key)` brings one into view. Sorting, `wide` and held rows remain shared. |
| `Note`, `ErrorNote` | `Note.title` puts the dot on the first line; error grounds are opaque. |
| `PendingTag` | "After the restart", "Changed, after the restart", or "In use until the restart". |
| `Elapsed`, `RunLink`, `RowRefusal`, `SecretNameSelect` | Shared elapsed time, linked working runs, dismissible row refusals and usable secret-name selection with reasons for disabled names. |

Red menu items use `--ui-tone-error`, field errors use 12 px text and pills follow `Tag`. These rules and
the configuration bar are shared by every configuration page.

The smallest supported width is 1024 px. Down to 768 px the menu folds below 992 px, tables scroll inside their cards and the run's tree folds behind a button. There is no phone layout.

A new provider form replaces automatic choices when its kind changes, preserves explicit choices and clears the old price source. It suggests only an unused eligible key name. A model-field refusal clears only when its id or provider changes; stale and general refusals stay until the next save. A missing provider is explained and blocks saving. A held model absent from both configurations stays struck through, without tags, an edit link or a menu, until the list is released.

## Code map

- `src/App.tsx`: authentication and the addressed page, with interrupted-upload recovery. Signing out ends the event stream, model and list requests and periodic reads; late answers are ignored. No list read or retry starts without a token.
- `src/Shell.tsx`, `src/shell.module.css`: grouped section menu, brand, connection state, fixed configuration bar below the header and browser colour scheme button.
- `src/ConfigurationBar.tsx`, `src/ConfigurationDialogs.tsx`: pending, invalid-file, restarting and restarted states; restart, discard and rollback explanations with named changes, working AI sessions and scripts.
- `src/theme.ts`: dark and violet palettes, spacing, font sizes, radii, Mantine defaults, component classes and variables that follow the tokens.
- `src/ui/`: tokens and shared page, card, table, badge, values, states, side panel (`panel.module.css`), confirmation dialog and form dialog pieces.
- `src/pages/{ProjectsPage,ProjectPage,ProjectState,SessionsPage,SessionsCard,SessionsTable,Ago}.tsx`: project and session pages, filters, state counts and tables.
- `src/pages/{RunsPage,RunsCard,RunsTable,RunPage}.tsx`, `src/lib/runLists.ts`, `src/pipeline/run/`: run lists and failure marks, the addressed run and its stored snapshot, the shared drawing, rounds and command output.
- `src/pages/{PipelinesPage,ProjectPipelines,PipelinesTable,PipelinePage,When}.tsx` owns the global and project pipeline lists, Scheduled filters, held row order, last-run and next-start facts, removal and the editor. `#/pipelines`, project `/pipelines` and `/pipelines/<id>` open them. The former `/pipeline` opens the project tab.
- `src/pipeline/FirstPipeline.tsx` and `src/pages/NewPipeline.tsx`: blank, example and Chat offers, plus a project choice for New pipeline. Project `/pipelines/new` and `/pipelines/example` open unsaved drafts.
- `src/lib/{pipelines,pipeline,pipelineWays,pipelineLayout,pipelineRoutes,pipelineRuns}.ts`: independent pipeline reads, block kinds, server-equivalent ways back, deterministic absent positions, preferred clear side lanes and labels, and run-state words. Equal polled documents preserve the drawing's viewport.
- `src/lib/{pipelineEdits,pipelineData,pipelineNew}.ts`: immutable document changes, reference and environment-variable rewrites, complementary connections, bounded circles and unsaved initial documents. `savedForm` sends only the fields Save reads, retaining their values and absent positions.
- `src/lib/usePipelines.ts`: mounted, token-guarded reads for registered folders absent from the global visibility listing. Project views, boxes and model removal share one read per folder, retain successful snapshots and offer retry; hidden documents never enter the global table. Global pipeline failures stay separate from projects and sessions, visible only where pipelines are shown, until a manual or periodic full read recovers.
- `src/lib/schedule.ts` reads and writes the ready schedule choices and formats the server's next start. The server owns the cron parser, time-zone rules and next occurrence, so the client waits for its answer after a schedule's timing changes.
- `src/pipeline/` holds the shared canvas, block cards, connection lines and labels, compact block strips and the editor's adjacent settings panels. `WhatFollows` shares the mouse's connection rules. `StartPanel` edits the image, inputs and schedules. `PanelBeside` extends the shared side panel and `Page.fill` gives the drawing the window's height.
- `src/pipeline/{usePipelineDraft,useLeaveGuard}.ts`: the draft, revision, undo history, save refusals, adopting the saved answer and guarded navigation. `PipelineEditor`, `EditorBar`, `PipelineTitle` and `CanvasNotes` keep selection, actions, naming and problems together. `route.holdRoute` holds an attempted address until leaving is confirmed.
- `src/pages/{EnvironmentsPage,BoxCard,BoxFacts,BoxActions,BoxDialog,BoxImageCard,BoxReadNote}.tsx`: filtered boxes, project Environment cards, shared actions and losses, image edits and dated failed reads. `src/lib/boxes.ts` keeps the last answer; `src/lib/boxWork.ts` keeps each tab's box acts and refusals outside page lifetimes.
- `src/pages/{SecretsPage,SecretForm}.tsx`, `src/lib/{boxSecrets,hosts}.ts`: saved and in-use secret names and hosts, pending additions/changes/removals, Keep it, name selection and pasted-host cleaning. Values are never fields. `EntryMenu` is the row menu that Secrets and SSH names share.
- `src/pages/{SSHNamesPage,SSHNameForm}.tsx`, `src/lib/sshNames.ts`: saved and in-use SSH names, what the server learnt about each at its start, and the command that checks a name on its machine. The client tries no login.
- `src/lib/{configuration,differences}.ts`: signed-in configuration reads, captured revisions, typed changes, shared restart state, refusals and names of pending settings. `useConfigurationAct` owns a configuration form's revision and dismissible refusal; the existing `useAct` owns ordinary asynchronous actions. `src/lib/live.ts` refreshes model facts after this tab's restart or an in-use provider/model change.
- `src/pages/{NewProject,ProjectChat,ChatLink}.tsx`, `src/lib/projectChat.ts`: project folder creation, opening its chat before the list refresh, routing into the shared conversation, and counting chat activity on Projects.
- `src/pipeline/run/{NewRun,RunInputFields}.tsx` keep the selected pipeline version and show its inputs. `src/pipeline/run/useRunLaunch.ts` submits through `src/lib/startRun.ts`, which retains the exact request through a lost reply. `src/lib/workingRuns.ts` reads current work and resolves block sessions to the image of their run.
- `src/lib/projects.ts`: the listed projects plus missing live-root folders and the form's preset folder, deduplicated by folder.
- `src/lib/route.ts`, `src/lib/sessionRows.ts`: hash addresses and live or ended session facts from `ListSessions` and `ListSessionDetails`.
- `src/lib/tabTitle.ts`, `src/lib/place.ts`: the browser tab's title and the place in a page.
- `src/lib/listView.ts`, `src/lib/models.ts`: remembered list views and shared model labels and short names.
- `src/lib/preview.ts`: plain previews and recognition of the daemon's status reports.
- `src/pages/{SessionPage,SessionEnd}.tsx`, `src/run/useRunPage.ts`: the addressed session, its chosen view, read mark, local sends, replacement navigation and the next step for an ended session.
- `src/run/{RunHead,RunActions,StopButton,StateBadge}.tsx`: identity, cost and tokens, actions shared by the page and rows, and shared state words.
- `src/run/{RunTree,TreeNode,RunPath}.tsx`, `tree.module.css`: the tree of conversations and processes, and a view's path above it.
- `src/run/{Timeline,Rows,Fold,FileRow,Prose,Time,Disclosure,LogError}.tsx`, `useFollowEnd.ts`, `items.ts`: the conversation, failed reads and scrolling.
- `src/run/{Call,CallView,LongText}.tsx`, `call.module.css`, `openCalls.ts`, `useAddressedCall.ts`: calls that open in place, bounded text and addressed calls.
- `src/run/{Composer,ModelSelect,Suggestions}.tsx`, `composer.module.css`, `composerKeys.ts`, `src/FileField.tsx`: input, model and effort, commands, files and drafts.
- `src/run/{SubagentList,SubagentLink,SubagentView,SubagentConversation}.tsx`, `useSubagents.ts`, `rounds.ts`, `subagentItems.ts`: subagents and stored conversations.
- `src/run/{RunFacts,ProcessList,ProcessOutput}.tsx`, `useRunRead.ts`: context and environment facts, background processes and their output; idle readers stop polling.
- `src/run/RunContext.ts`, `run.module.css`, `prose.module.css`: the run identity, run and conversation layout, and Markdown styles.
- `src/pages/{ProvidersPage,ProviderForm,ProviderFields,ConnectionTest}.tsx`, `src/lib/providers.ts`: provider cards, unsaved connection checks and key-name forms.
- `src/pages/{ModelsPage,ModelTable,ModelForm,RemoveModel}.tsx`, `src/lib/configuredModels.ts`: saved/in-use model rows, catalog facts, offered ids and two-act default removal.
- `src/ui/{Card,Values,SidePanel,ConfirmDialog,SecretNameSelect}.tsx`: card grids and Add cards, warning tags, retained forms, confirmation ticks and eligible secret names.
- `src/lib/token.ts`: token store (localStorage `coagent.token`), shared adoption and removal of a `#token=` fragment on load and while signed out, `forgetToken`, `useAuth`.
- `src/lib/client.ts`: transport (bearer interceptor), service clients, `handleApiError` (Unauthenticated returns to the gate).
- `src/lib/readMarks.ts`: what this browser has read of each run.
- `src/lib/store.ts`: live state, root state words and serialized list reads; missing tokens and responses from an old token cannot create errors or retries.
- `src/lib/live.ts`: one mounted client's stream/model loops, interruptible backoffs and intervals, ended by its cleanup; list reads at mount and each subscription handshake.
- `src/lib/send.ts`: operator sends kept in localStorage until `ListInputs` returns them.
- `src/Md.tsx`: Markdown with raw HTML off, fence attributes dropped, links only to `http`, `https`, `mailto` and `#`, images as links.
- `src/Boundary.tsx`: a render error shows a message's plain text, or a way back to Runs for the whole page, instead of unmounting the client.
- `src/Gate.tsx`, `src/lib/nonce.ts`: the token gate and the page's style nonce.
- `buf.gen.yaml`: generation template (protoc-gen-es, `target=ts`); the repo's root `buf.gen.yaml` is untouched.
- `src/**/*.test.ts`: unit tests for root state words, conversation placement and send matching; `src/test/browser.ts` stands in for the URL and web storage the modules read at load.

int64 fields are `bigint` in TypeScript; convert with `String()` for display.
