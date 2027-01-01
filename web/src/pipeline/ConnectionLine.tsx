import { ActionIcon } from "@mantine/core";
import { IconPlus } from "@tabler/icons-react";
import { EdgeLabelRenderer, type Edge, type EdgeProps } from "@xyflow/react";
import { useContext, useState } from "react";
import type { Connection } from "../gen/coagent/v1/coagent_pb";
import { pathOf, type Route } from "../lib/pipelineRoutes";
import { labelLines } from "./connectionWords";
import { AddBlock } from "./AddBlock";
import { CanvasContext } from "./CanvasContext";
import css from "./drawing.module.css";
import { focusCanvasItem } from "./focus";
import { RunMarksContext } from "./run/RunMarks";

export type DrawnConnection = Edge<{ connection: Connection; route: Route; faulty?: boolean }, "connection">;

const LINE_HEIGHT = 15;
const TURN = { down: 0, left: 90, right: -90 };

// Close enough to the font at 11.5px, and known before the first frame.
const lineWidth = (line: string) => [...line].reduce((sum, c) => sum + (/[A-Z0-9_{}]/.test(c) ? 7.5 : 5.5), 0);

export function labelSize(connection: Connection) {
  const lines = labelLines(connection);
  const longest = Math.max(0, ...lines.map(lineWidth));
  return { width: longest && Math.round(longest) + 20, height: lines.length * LINE_HEIGHT + 6 };
}

function Label({
  id,
  connection,
  at,
  selected,
  faulty,
  way,
}: {
  id: string;
  connection: Connection;
  at: Route["label"];
  selected?: boolean;
  faulty?: boolean;
  way?: "taken" | "passed";
}) {
  const lines = labelLines(connection);
  if (!lines.length) return null;
  const { width, height } = labelSize(connection);
  return (
    <EdgeLabelRenderer>
      <svg
        className={`${css.connection} nodrag nopan`}
        data-selected={selected || undefined}
        data-faulty={faulty || undefined}
        data-way={way}
        aria-hidden="true"
        // It is drawn outside its line, which a click on it must focus for the Delete key.
        onClick={() => focusCanvasItem(id)}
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

function Insert({
  id,
  connection,
  at,
  shown,
}: {
  id: string;
  connection: Connection;
  at: Route["label"];
  shown: boolean;
}) {
  const adding = useContext(CanvasContext);
  if (!adding) return null;
  const { width } = labelSize(connection);
  const x = width ? at.x + width / 2 + 13 : at.x;
  const { from, to } = connection;
  const between = from ? `Between ${from} and ${to}` : `Before ${to}`;
  return (
    <EdgeLabelRenderer>
      <span
        className={`${css.insert} nodrag nopan nokey`}
        data-shown={shown || undefined}
        style={{ transform: `translate(${x}px, ${at.y}px) translate(-50%, -50%)` }}
      >
        <AddBlock place={between} onAdd={(kind) => adding.into(kind, id)}>
          <ActionIcon className={css.plus} variant="default" size={20} aria-label={`Insert a block: ${between}`}>
            <IconPlus size={12} stroke={2} />
          </ActionIcon>
        </AddBlock>
      </span>
    </EdgeLabelRenderer>
  );
}

export function ConnectionLine({ id, data, selected }: EdgeProps<DrawnConnection>) {
  const [over, setOver] = useState(false);
  const marks = useContext(RunMarksContext);
  if (!data) return null;
  const { connection, route, faulty } = data;
  const way = marks?.wayOf(connection);
  const end = route.points[route.points.length - 1];
  const path = pathOf(route.points, 8);
  return (
    <>
      <g
        className={css.connection}
        data-selected={selected || undefined}
        data-faulty={faulty || undefined}
        data-way={way}
        onMouseEnter={() => setOver(true)}
        onMouseLeave={() => setOver(false)}
      >
        <path d={path} className={css.reach} />
        <path d={path} className={css.line} />
        <path
          d="M-4.5 -9L0 -1L4.5 -9Z"
          className={css.arrow}
          transform={`translate(${end.x} ${end.y}) rotate(${TURN[route.arrow]})`}
        />
        <Label id={id} connection={connection} at={route.label} selected={selected} faulty={faulty} way={way} />
      </g>
      <Insert id={id} connection={connection} at={route.label} shown={!!selected || over} />
    </>
  );
}
