import "@xyflow/react/base.css";
import { ActionIcon, Tooltip, useComputedColorScheme } from "@mantine/core";
import { IconFocusCentered, IconLayoutGrid, IconMinus, IconPlus, type Icon } from "@tabler/icons-react";
import {
  Background,
  ConnectionLineType,
  Panel,
  ReactFlow,
  ReactFlowProvider,
  useOptionsStore,
  useReactFlow,
  useReactFlowStoreApi,
  useViewportStore,
  type EdgeChange,
  type FitViewOptions,
  type NodeChange,
  type OnNodesChange,
  type OnSelectionChangeParams,
} from "@xyflow/react";
import { useContext, useEffect, useMemo, useRef, type ReactNode } from "react";
import type { Pipeline, PipelineProblem } from "../gen/coagent/v1/coagent_pb";
import { BLOCK } from "../lib/pipelineLayout";
import { canConnect } from "../lib/pipelineWays";
import { S } from "../lib/store";
import { BlockCard, StartMark } from "./BlockCard";
import { CanvasContext, type Adding } from "./CanvasContext";
import { ConnectionLine, type DrawnConnection } from "./ConnectionLine";
import { drawnBlocks, drawnConnections, fitPadding, nameOf, SMALLEST, type Drawn } from "./drawing";
import css from "./drawing.module.css";
import { RunMarksContext } from "./run/RunMarks";

const BLOCK_TYPES = { block: BlockCard, start: StartMark };
const CONNECTION_TYPES = { connection: ConnectionLine };
const PRO_OPTIONS = { hideAttribution: true };
const DELETE_KEYS = ["Delete", "Backspace"];
const GRID: [number, number] = [8, 8];
// A hand moves the mouse a little while it clicks, which would count as panning or as dragging a block.
const CLICK_REACH = 4;
const NO_PROBLEMS: PipelineProblem[] = [];

export type CanvasEdits = Adding & {
  onMove: (block: string, x: number, y: number, gesture?: number) => void;
  onConnect: (from: string, to: string) => void;
  onDelete: (id: string) => void;
  onArrange: () => void;
};

const WORDS = {
  "node.a11yDescription.default": "Press Enter to open the block, arrow keys to move it, Delete to remove it.",
  "node.a11yDescription.keyboardDisabled": "Press Enter to open the block.",
  "edge.a11yDescription.default": "Press Enter to open the connection, Delete to remove it.",
};

type Props = {
  pipeline: Pipeline;
  /** A block's name or a connection's id. */
  selected?: string;
  onSelect: (id: string) => void;
  onLeave?: (id: string) => void;
  edits?: CanvasEdits;
  problems?: PipelineProblem[];
  children?: ReactNode;
};

function Control({ label, icon: ControlIcon, onClick }: { label: string; icon: Icon; onClick: () => void }) {
  return (
    <Tooltip label={label} position="right">
      <ActionIcon size={28} radius={0} aria-label={label} onClick={onClick}>
        <ControlIcon size={15} stroke={1.6} />
      </ActionIcon>
    </Tooltip>
  );
}

function Controls({ whole, onArrange }: { whole: FitViewOptions; onArrange?: () => void }) {
  const view = useReactFlow();
  const showAll = () => void view.fitView({ ...whole, minZoom: SMALLEST });
  return (
    <Panel position="bottom-left" className={`${css.controls} nokey`}>
      <Control label="Zoom in" icon={IconPlus} onClick={() => void view.zoomIn()} />
      <Control label="Zoom out" icon={IconMinus} onClick={() => void view.zoomOut()} />
      <Control label="Show the whole pipeline" icon={IconFocusCentered} onClick={showAll} />
      {onArrange ? <Control label="Arrange the blocks" icon={IconLayoutGrid} onClick={onArrange} /> : null}
    </Panel>
  );
}

/** Keeps the drawing in the middle when a panel or a note takes room, and brings a chosen block into view. */
function useSteady(selected: string) {
  const box = useRef<HTMLDivElement>(null);
  const size = useRef({ width: 0, height: 0 });
  const height = useViewportStore(({ height }) => height);
  const view = useReactFlow<Drawn, DrawnConnection>();
  useEffect(() => {
    const room = box.current;
    if (!room) return;
    const { x, y, zoom } = view.getViewport();
    const was = size.current;
    const { clientWidth: width, clientHeight } = room;
    size.current = { width, height: clientHeight };
    const right = was.width && (width - was.width) / 2;
    const down = was.height && (clientHeight - was.height) / 2;
    const card = view.getNode(selected);
    const block = card?.position;
    const cardHeight = card?.height ?? BLOCK.height;
    const left = block ? block.x * zoom + x + right : 0;
    const top = block ? block.y * zoom + y + down : 0;
    const isSeen =
      left >= 0 &&
      top >= 0 &&
      left <= width - BLOCK.width * zoom &&
      top <= clientHeight - cardHeight * zoom;
    if (block && !isSeen) void view.setCenter(block.x + BLOCK.width / 2, block.y + cardHeight / 2, { zoom });
    else if (right || down) void view.setViewport({ x: x + right, y: y + down, zoom });
  }, [selected, height]);
  return box;
}

const isFocusHere = () => {
  const focused = document.activeElement;
  return !focused || focused === document.body || !!focused.closest(".react-flow");
};

/** Until the library has fitted the drawing once, it stands in the corner and would jump into its place. */
function useFitted(): boolean {
  const waits = useOptionsStore(({ fitViewQueued }) => fitViewQueued);
  const fitted = useRef(false);
  if (!waits) fitted.current = true;
  return fitted.current;
}

type Changes = (NodeChange<Drawn> | EdgeChange<DrawnConnection>)[];

function View({ pipeline, selected = "", onSelect, onLeave, edits, problems = NO_PROBLEMS, children }: Props) {
  const scheme = useComputedColorScheme();
  const gesture = useRef({ index: 0, active: false });
  const box = useSteady(selected);
  const fitted = useFitted();
  const marks = useContext(RunMarksContext);
  // A block names its model, and the models can arrive after the pipeline.
  const blocks = useMemo(() => drawnBlocks(pipeline, selected, problems, marks), [pipeline, selected, problems, marks, S.models]);
  const connections = useMemo(() => drawnConnections(pipeline, selected, problems), [pipeline, selected, problems]);
  const viewport = useReactFlowStoreApi().viewportStore;
  const whole = useMemo(
    (): FitViewOptions => ({
      get padding() {
        return fitPadding(blocks, connections, viewport.getState());
      },
      maxZoom: 1,
      minZoom: SMALLEST,
    }),
    [blocks, connections, viewport],
  );

  const chooseAmong = (items: { id: string }[], changesOf: (id: string) => Changes) => {
    for (const { id } of items) {
      for (const change of changesOf(id)) {
        if (change.type !== "select") continue;
        if (change.selected) onSelect(id);
        else onLeave?.(id);
      }
    }
  };
  const onNodesChange: OnNodesChange<Drawn> = (changes) => {
    chooseAmong(blocks, (id) => changes.getForElement(id));
    for (const { id } of blocks) {
      for (const change of changes.getForElement(id)) {
        if (change.type === "position" && change.position) {
          const drag = gesture.current.active ? gesture.current.index : undefined;
          edits?.onMove(id, change.position.x, change.position.y, drag);
        }
      }
    }
  };
  const remove = async ({ nodes: [block], edges: [connection] }: OnSelectionChangeParams) => {
    const id = block?.id ?? connection?.id;
    if (id && isFocusHere()) edits?.onDelete(id);
    return false;
  };

  return (
    <CanvasContext value={edits ?? null}>
      <div ref={box} className={css.canvas} data-edited={!!edits || undefined} data-fitted={fitted || undefined}>
        <ReactFlow<Drawn, DrawnConnection>
          nodes={blocks}
          edges={connections}
          nodeTypes={BLOCK_TYPES}
          edgeTypes={CONNECTION_TYPES}
          onNodesChange={onNodesChange}
          onNodeDragStart={() => {
            gesture.current.index++;
            gesture.current.active = true;
          }}
          onNodeDragStop={() => {
            gesture.current.active = false;
          }}
          onEdgesChange={(changes) => chooseAmong(connections, (id) => changes.getForElement(id))}
          onPaneClick={() => (onLeave ? onLeave(selected) : onSelect(""))}
          onConnect={({ source, target }) => edits?.onConnect(nameOf(source), target)}
          isValidConnection={({ source, target }) => canConnect(pipeline, nameOf(source), target)}
          onBeforeDelete={remove}
          nodesDraggable={!!edits}
          nodesConnectable={!!edits}
          elementsSelectable
          elevateEdgesOnSelect={false}
          deleteKeyCode={edits ? DELETE_KEYS : null}
          connectionLineType={ConnectionLineType.SmoothStep}
          connectionRadius={125}
          paneDragThreshold={CLICK_REACH}
          nodeDragThreshold={CLICK_REACH}
          snapToGrid
          snapGrid={GRID}
          multiSelectionKeyCode={null}
          selectionKeyCode={null}
          minZoom={SMALLEST}
          maxZoom={1.5}
          fitView
          fitViewOptions={whole}
          forceColorMode={scheme}
          ariaLabelConfig={WORDS}
          aria-label="Pipeline"
          proOptions={PRO_OPTIONS}
        >
          <Background gap={16} size={1.5} color="var(--ui-canvas-dot)" />
          <Controls whole={whole} onArrange={edits?.onArrange} />
          {children}
        </ReactFlow>
      </div>
    </CanvasContext>
  );
}

/** Draws a pipeline: its blocks, their connections and the start of the run. */
export function Canvas(props: Props) {
  return (
    <ReactFlowProvider fitView>
      <View {...props} />
    </ReactFlowProvider>
  );
}
