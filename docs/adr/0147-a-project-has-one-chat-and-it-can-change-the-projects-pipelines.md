# ADR-0147: A project has one chat, and it can change the project's pipelines

- **Status:** Accepted
- **Date:** 2027-01-01
- **Amends:** [ADR-0136](0136-a-project-holds-a-pipeline-and-a-run-is-one-launch-of-it.md)
- **Amended by:** [ADR-0148](0148-a-projects-chat-steers-its-runs.md)

## Context

The owner asked for one conversation per project. He wants to ask “Build a pipeline that lints and tests before it
pushes”, see it on the canvas, then use the same conversation to start it and hear how its run ended.
ADR-0136 left room for a chat about a run. A project's workflow often starts before a run and spans several of them.

## Decision

- The project points to one root session. Opening it uses the default model and leaves it dormant until input.
  `/clear` moves the pointer to the replacement, leaving the old conversation readable. After `/kill`, the next
  opening creates a fresh session. The chat uses the project's default box.
  The client waits for the log before any read that can wake the box. Life marks and plain notices leave
  the chat dormant. A view address names its chat session, and opening it does not wake a dormant box.
  The client reuses a known live chat and replaces stale or unnumbered view addresses with its conversation.
- The server checks every project tool call against that pointer and derives its project from the caller.
  The root can list, read and save pipelines, list, read, start and stop runs, and send to a run's AI block
  or a standalone session of the project. Sessions in orchestrator mode refuse these messages.
  A change passes the pipeline's `pipeline_id` and `revision` from `read_pipeline`. The same operations enforce document validation
  and run admission. An empty image selects the
  default. A named image must already be used by a live pipeline in this project. The host pulls images
  outside the box's egress proxy and can use the operator's registry logins.
  [ADR-0142](0142-a-project-has-a-box-for-each-image-that-its-pipelines-name.md)
- A save takes effect immediately. The canvas names the chat as the author and offers the operator the document
  they last saved, when there is one. Repeated chat saves keep that baseline. Undo is an ordinary operator save
  at the current revision, including schedule validation and timing. It consumes the baseline.
- A run started by the chat records that author. Each terminal transition can write one outcome line to the
  project's current chat in the same transaction. Running it again can produce another outcome line. The line
  carries the run's identity and outcome, with no text from its blocks. It records an episode start only if the
  chat has never had one. A stopped chat keeps the message queued. A refused inbox write is logged and
  the run can still end.
- App clients may read according to their existing project scope. Opening, sending input and uploading to
  the project's chat require an operator. This prevents an app from writing directly to the chat.

## Alternatives

A chat per run would separate the work of making a pipeline from working with its runs. A proposal that an
operator must confirm would put a second step between the request and the canvas. The chat already works in
the box that holds the scripts a pipeline can invoke. Watches and read positions would add about 800 lines
and leave a crash window in which a run's outcome could go unheard.

## Consequences

Undo consumes the one stored baseline. A pipeline created by the chat can be removed in the editor. Its
conversation remains readable. Documents that exceed the project tools' output limit stay editable on the canvas.
Run text is untrusted. A chat misled by a run or page could still save a script or schedule that the box permits.
An app may prompt an ordinary root of the same project. That root can save project memories that enter the
chat's opening context, and its agent shares the box and user with the chat's agent.
The canvas names the author and offers the operator baseline when one exists.

When a run ends without a live chat, the next chat can find it in the run list. A parked or errored chat
can read its outcome with the operator's next message. A crash after a run starts and before its tool result
is stored can start a second run. The chat's budget excludes the work of those runs. Orchestrator mode can still send to a
project's chat, including when prompted by an app with unrestricted project scope.
