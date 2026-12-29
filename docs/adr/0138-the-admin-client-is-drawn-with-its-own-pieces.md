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

- **The look is shared between tokens, theme and pieces.** `web/src/ui/tokens.css` defines scheme-dependent surface,
  text, accent and state colours, shadows, and shared surface and control radii. `web/src/theme.ts` defines the two
  ten-step dark and violet palettes, spacing, font sizes and radius scale, and maps Mantine's surface and text variables
  to the tokens. Default primary buttons and the menu's count use the theme's violet palette, separately from the
  scheme's accent tokens.
  Some fixed radii remain in component styles, including tags in `web/src/ui/values.module.css` and the count in
  `web/src/shell.module.css`.
- **Pages are drawn with the pieces in `web/src/ui`:** page, card, table, badge, values, states, side panel, dialog. A
  page does not use the library's table, badge, alert, drawer, modal, loader or pagination directly.
- **States have five tones:** ok, busy, attention, error and idle. A new state picks one of them; it brings no colour.
- **One icon set, `@tabler/icons-react`,** pinned and bundled as inline SVG.
- **The content security policy is unchanged.**

## Consequences

- Shared tokens and theme settings change the components that use them; local component styles own their remaining details.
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
