import { EdgeLabelRenderer, type Edge, type EdgeProps } from "@xyflow/react";
import type { Connection } from "../gen/coagent/v1/coagent_pb";
import { pathOf, type Route } from "../lib/pipelineRoutes";
import { labelLines } from "./connectionWords";
import css from "./drawing.module.css";

export type DrawnConnection = Edge<{ connection: Connection; route: Route }, "connection">;

const LINE_HEIGHT = 15;
const TURN = { down: 0, left: 90, right: -90 };

// Close enough to the font at 11.5px, and known before the first frame.
const lineWidth = (line: string) => [...line].reduce((sum, c) => sum + (/[A-Z0-9_{}]/.test(c) ? 7.5 : 5.5), 0);

export function labelSize(connection: Connection) {
  const lines = labelLines(connection);
  const longest = Math.max(0, ...lines.map(lineWidth));
  return { width: longest && Math.round(longest) + 20, height: lines.length * LINE_HEIGHT + 6 };
}

function Label({ connection, at, selected }: { connection: Connection; at: Route["label"]; selected?: boolean }) {
  const lines = labelLines(connection);
  if (!lines.length) return null;
  const { width, height } = labelSize(connection);
  return (
    <EdgeLabelRenderer>
      <svg
        className={`${css.connection} nodrag nopan`}
        data-selected={selected || undefined}
        aria-hidden="true"
        width={width}
        height={height}
        viewBox={`${-width / 2} ${-height / 2} ${width} ${height}`}
        style={{
          position: "absolute",
          overflow: "visible",
          pointerEvents: "all",
          cursor: "pointer",
          transform: `translate(${at.x - width / 2}px, ${at.y - height / 2}px)`,
        }}
      >
        <rect className={css.labelGround} x={-width / 2} y={-height / 2} width={width} height={height} rx={6} />
        {lines.map((line, i) => (
          <text
            key={line}
            className={css.label}
            y={(i - (lines.length - 1) / 2) * LINE_HEIGHT}
            textAnchor="middle"
            dominantBaseline="central"
          >
            {line}
          </text>
        ))}
      </svg>
    </EdgeLabelRenderer>
  );
}

export function ConnectionLine({ data, selected }: EdgeProps<DrawnConnection>) {
  if (!data) return null;
  const { connection, route } = data;
  const end = route.points[route.points.length - 1];
  const path = pathOf(route.points, 8);
  return (
    <g className={css.connection} data-selected={selected || undefined}>
      <path d={path} className={css.reach} />
      <path d={path} className={css.line} />
      <path
        d="M-4.5 -9L0 -1L4.5 -9Z"
        className={css.arrow}
        transform={`translate(${end.x} ${end.y}) rotate(${TURN[route.arrow]})`}
      />
      <Label connection={connection} at={route.label} selected={selected} />
    </g>
  );
}
