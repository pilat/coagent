# ADR-0118: The context breakdown is an estimate with remembered overhead

- **Status:** Accepted
- **Date:** 2026-12-05

## Context

`/status` shows one context figure: the compaction projection, the provider's last measured prompt plus a
len/4 estimate of what was appended since. A web client wants to show what fills the window: system prompt,
tool definitions, compaction summary, user and assistant text, tool calls, tool results and images. It wants it
for idle roots too, which have no runner and so no live prompt or registry.

Providers report one prompt total per request and nothing per part. The transcript stores the conversation,
but not the system prompt or the tool definitions; those are rebuilt at each activation from the project,
skills and MCP servers, which can change while the root is idle.

## Decision

The breakdown is a len/4 estimate per part, the same arithmetic the compaction projection uses, and is labelled
as such. It never claims to be a measurement and need not sum to the measured total.

- While a runner is live, the session estimates every part from its in-memory request (`LIVE`), and the total
  is the compaction projection.
- An idle root reports its last measured request on its current model as the total. Conversation parts are
  estimated from its stored current context (`STORED`), with the same function the live loop uses.
- System prompt and tool definitions of an idle root are the sizes its runner last recorded (`REMEMBERED`,
  dated). The session writes them as the `context_overhead` session attribute inside the model-response step
  commit, only when they differ from the last remembered pair, and reloads them when it is constructed. No
  column or migration is added.
- A root never recorded reports one `UNMEASURED_OVERHEAD` part (`REMAINDER`): the last measured request minus
  the estimate of the conversation it carried, never negative. A root with neither measurement nor parts has no
  context figure.
- The daemon caches each idle root's conversation parts in memory, keyed by its active message count, newest
  message id and measured count, so repeated status reads do not reload an unchanged transcript.

## Consequences

- Clients get a breakdown for every root at no provider cost, with each part saying how it was obtained.
- Estimates drift from tokenizer reality: code and non-English text are undercounted, images use the existing
  per-image estimate.
- A remembered overhead is stale once the project's instructions, skills or MCP servers change while the root is
  idle; `remembered_at` lets a client say so. The next model step records the new sizes.
- The idle-parts cache keeps one small entry per root read since start and is never evicted; it is lost on
  restart and rebuilt on demand.
- Roots that last ran before this change show the remainder part until their next model step.

## Alternatives Considered

- **Provider token-counting endpoints per part.** Extra calls, provider-specific, unavailable for some
  OpenAI-compatible backends, and paid per status read.
- **Rebuilding the system prompt and tool registry for an idle root.** It means assembling a session stack,
  MCP clients included, to answer a read, and could still differ from what the last request carried.
- **A dedicated column or table for overhead.** A migration for two numbers that only a status read consults;
  the attribute is written in the step transaction that already updates the session row.
- **Recording the overhead on every step.** It rewrites the session row each step for an unchanged value.
- **No breakdown for idle roots.** Most roots a client looks at are idle.
