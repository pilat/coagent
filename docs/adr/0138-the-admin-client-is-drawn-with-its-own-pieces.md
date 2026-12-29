# ADR-0138: The admin client is drawn with its own pieces

- **Status:** Accepted
- **Date:** 2026-12-29
- **Amends:** [ADR-0137](0137-the-web-client-is-an-admin-client-on-mantine.md) — one icon set is bundled, and pages are drawn with the client's own pieces

## Context

[ADR-0137](0137-the-web-client-is-an-admin-client-on-mantine.md) chose Mantine and added nothing to it: no theme and no
icons. Each page then set its own table, badge colours and empty text from the library's defaults. The pages worked and
did not look like one product, and the same state had different colours on different pages. The owner rejected the look
and named his own console, aikano, as the donor of its style.

## Decision

- **The look is data in one place.** `web/src/ui/tokens.css` holds every colour, radius and shadow for both schemes.
  The theme points Mantine's own variables at them.
- **Pages are drawn with the pieces in `web/src/ui`:** page, card, table, badge, values, states, side panel, dialog. A
  page does not use the library's table, badge, alert, drawer, modal, loader or pagination directly.
- **States have five tones:** ok, busy, attention, error and idle. A new state picks one of them; it brings no colour.
- **One icon set, `@tabler/icons-react`,** pinned and bundled as inline SVG.
- **The content security policy is unchanged.**

## Consequences

- A change of the look is a change of the tokens or of one piece, and every page follows.
- A page that needs something new extends a piece first, which is slower than styling it in place.
- The rule about direct use is kept by review and by a search named in `web/README.md`; no linter checks it.
- The built client grows by about 50 kB.

## Alternatives Considered

- **A theme only, with stock components on the pages.** Less code, but a theme cannot give a table its card, its empty
  state or its paging, and each page would solve them again.
- **Copying aikano's stylesheet as it is.** Its text colours are too faint to read in light mode, and a third of it
  serves pages that coagent does not have.
- **A component library with a ready look.** ADR-0137 rejected templates for their licences and for source copied into
  the tree; that still holds.
