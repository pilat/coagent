import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { isAi } from "../lib/pipeline";
import { BLOCK, START_MARK, startSpot } from "../lib/pipelineLayout";
import { pathOf, routes } from "../lib/pipelineRoutes";
import css from "./miniature.module.css";

const MARGIN = 8;
const ROOM = { x: 44, y: 20 };
// A pipeline of a few blocks is not drawn larger than one of four rows.
const LEAST = 420;

const noLabel = () => ({ width: 0, height: 0 });

export function Miniature({ pipeline }: { pipeline: Pipeline }) {
  const start = startSpot(pipeline);
  const places = pipeline.blocks.map(({ position }) => ({ x: position?.x ?? 0, y: position?.y ?? 0 }));
  const empty = { x: start.x, y: start.y + START_MARK.above };
  const all = [start, ...(places.length ? places : [empty])];
  const left = Math.min(...all.map(({ x }) => x)) - MARGIN;
  const width = Math.max(...all.map(({ x }) => x)) + BLOCK.width + ROOM.x - left;
  const height = Math.max(...all.map(({ y }) => y)) + BLOCK.height + ROOM.y - start.y;
  const spare = Math.max(MARGIN, (LEAST - height) / 2);
  const middle = BLOCK.width / 2;
  return (
    <svg className={css.miniature} viewBox={`${left} ${start.y - spare} ${width} ${height + 2 * spare}`} aria-hidden>
      {routes(pipeline, noLabel).map(({ points }, i) => (
        <path key={i} d={pathOf(points, 4)} className={css.line} />
      ))}
      <rect
        className={css.start}
        {...start}
        width={START_MARK.width}
        height={START_MARK.height}
        rx={START_MARK.height / 2}
      />
      <text className={css.name} x={start.x + middle} y={start.y + START_MARK.height / 2}>
        Run starts
      </text>
      {pipeline.blocks.map((block, i) => (
        <g key={block.name}>
          <rect className={css.block} data-ai={isAi(block) || undefined} {...places[i]} {...BLOCK} rx={10} />
          <text className={css.name} x={places[i].x + middle} y={places[i].y + BLOCK.height / 2}>
            {block.name}
          </text>
        </g>
      ))}
      {places.length ? null : (
        <>
          <path className={css.open} d={`M${empty.x + middle} ${start.y + START_MARK.height}V${empty.y}`} />
          <rect className={css.open} {...empty} {...BLOCK} rx={10} />
          <path className={css.plus} d={`M${empty.x + middle - 11} ${empty.y + 32}h22m-11 -11v22`} />
        </>
      )}
    </svg>
  );
}
