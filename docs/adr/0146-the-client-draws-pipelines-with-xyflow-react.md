# ADR-0146: The client draws pipelines with @xyflow/react

- **Status:** Accepted
- **Date:** 2026-12-31
- **Amends:** [ADR-0137](0137-the-web-client-is-an-admin-client-on-mantine.md) — a shared canvas draws stored pipelines

## Context

The server stores pipelines with blocks, connections, conditions, limits and optional positions.
An operator needs to read their shape and settings. The canvas also needs zoom, keyboard selection
and a foundation for later dragging; reproducing these interactions would become a separate UI library.

## Decision

Use exactly `@xyflow/react` 13.1.0, under the MIT licence, with React 19. Import its base CSS;
its DOM positioning needs no extra style element or change to the Content-Security-Policy.
The client owns every visible card, line, label, colour and control. Its layout fills only absent
positions, deterministically, and its routes prefer clear side lanes, with ways back beside the blocks.
The library's default routes cross cards and do not express the server's way-back rule.

All canvases use `pipeline/Canvas.tsx`, which sets `proOptions.hideAttribution` to true.
The makers' link is absent; the bundled MIT notice stays in the build's `licenses.md`.
Runs and Sessions are listed apart. The same canvas draws the run's stored pipeline with the server's block
states and paths taken. A run's AI blocks lead to the existing session page within the run's tree.

## Consequences

The client gains about 0.3 MB uncompressed. A thirty-block column needs zoom to read its names.
Stored scripts, messages, instructions and conditions stay literal text in the read-only panel.
The browser check requires sized cards and lines under the server's existing policy, and a fresh
equal pipeline answer must preserve the viewport. The drawing has no picture export.

## Alternatives Considered

- Handwritten SVG alone would also require maintaining zoom, selection, keyboard and later dragging.
- The library's complete style sheet and default cards would introduce a second visual system.
- Automatic arrangement of every block would move positions the operator or another client stored.
