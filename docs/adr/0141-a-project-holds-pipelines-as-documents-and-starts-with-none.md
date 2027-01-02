# ADR-0141: A project holds pipelines as documents, and starts with none

- **Status:** Accepted
- **Date:** 2026-12-30
- **Amends:** [ADR-0136](0136-a-project-holds-a-pipeline-and-a-run-is-one-launch-of-it.md)
- **Amended by:** [ADR-0143](0143-the-server-walks-a-run-by-its-own-ledger.md)
- **Amended by:** [ADR-0144](0144-a-command-block-runs-in-the-box-without-a-session-or-an-agent.md) — documents also carry scripts, command kinds and log references
- **Amended by:** [ADR-0151](0151-a-group-is-a-block-that-holds-a-small-pipeline.md)

## Context

ADR-0136 gave every project one constant AI block, served with the project and never stored.
The operator now needs several named pipelines, made by hand, by a script and later through a project's
chat. A new project must have none: choosing what work to run belongs to the operator.

The editor and other clients need one checked document they can read and replace whole. Storing each
block and connection separately would fix database structure around fields that clients do not query.
Execution is a separate concern; accepting a document must not imply that anything can launch it yet.

## Decision

- Keep each pipeline as one JSON document: `name`, optional `image`, `inputs`, `blocks` and `connections`.
  A project holds any number, with unique live names, and starts with none. Saving replaces the whole
  document using its revision; removing a pipeline frees its name and retains its row.
- Make `pipeline.Validate` the sole authority for document rules. It is pure, imports only the shared
  controller vocabulary and standard library, and returns at most 100 problems with their block or connection.
  When more remain, its final problem is a note for the whole pipeline. Connection, block-reference and path
  checks run only within 30 blocks and 128 KiB.
  `pipelinestore` owns SQLite and refuses only a taken name or stale revision beyond those rules.
- Keep only AI blocks and the references that their messages and connection tests can name. No script,
  schedule, log reference or launch call is part of this contract. A stored document executes, renders
  and sends nothing. Its fields are not scanned, hidden or marked as credentials.
- Keep block and input names distinct under their environment-variable spellings from the outset.
  This preserves documents when programs can consume their values. A message or a connection test's value
  may name at most 20 values, counting repeated references, to bound its eventual expansion and stored size.
- Preserve an absent block position as absent; an explicit position at 0/0 is a real location.
- Keep, validate and serve the optional image from the first stored document. It has at most 512 bytes,
  no leading `-`, whitespace or control characters, under the same `config.CheckBoxImage` rule as
  `box.image`. Saving does not ask Docker to resolve or fetch it, and no execution uses it yet.
- Remove the constant `Project.pipeline` and `StartCondition` contract; reserve the project's former
  `pipeline` field number and name. Existing root sessions become no pipeline's runs. The web client drops the
  constant block's pages; clients use `PipelineService` to list, save and remove documents.

## Consequences

The document's field names and validation rules are a durable contract for clients and later execution.
A pipeline can be kept even though the server launches none. No migration adds a pipeline to an existing
project. Saving keeps no earlier document version; a stale writer must reload instead of overwriting.

Pure rules and the database have separate owners. Model and image checks enter validation as functions,
so the rules cannot reach configuration files, a database or Docker. App clients read the full documents
of their scoped projects, including instructions, but only operators save or remove them.

An empty `ListPipelines.work_dir` uses exactly the project listing behind `ListProjects`: registered,
non-hidden folders that exist, with a live root required for temporary projects. An explicit directory
reads any registered project's pipelines, listed or not, subject to the app's project scope.

The server's walk and a run's durable execution remain separate decisions. Ordinary sessions and their
creation, messages and lifecycle keep working independently of pipeline documents.

## Alternatives Considered

- **Tables of blocks and connections.** They buy queries nobody needs and require schema changes for
  new document fields. Whole-document replacement and later execution snapshots need the whole object.
- **YAML files in the project's folder.** They could be versioned with the code, but the server does not
  read project contents under ADR-0131 and its amendments. An agent could change the operator's document,
  and two writers would meet in an ordinary file without the store's revision check.
- **One package for rules and storage.** It would let pure rules reach the database and mix validation
  with the ledger's ownership as execution grows. The two responsibilities have separate boundaries.
- **A default pipeline for every project.** The operator rejected silently created work. Existing
  projects and new projects both begin with no pipeline.
