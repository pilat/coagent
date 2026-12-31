import type { Edge, EdgeProps } from "@xyflow/react";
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

function Label({ connection, at }: { connection: Connection; at: Route["label"] }) {
  const lines = labelLines(connection);
  if (!lines.length) return null;
  const { width, height } = labelSize(connection);
  return (
    <g transform={`translate(${at.x} ${at.y})`}>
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
    </g>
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
      <Label connection={connection} at={route.label} />
    </g>
  );
}
