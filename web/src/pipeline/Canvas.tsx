import "@xyflow/react/base.css";
import { ActionIcon, Tooltip, useComputedColorScheme } from "@mantine/core";
import { IconFocusCentered, IconMinus, IconPlus, type Icon } from "@tabler/icons-react";
import {
  Background,
  Panel,
  ReactFlow,
  ReactFlowProvider,
  useReactFlow,
  useViewportStore,
  type EdgeChange,
  type FitViewOptions,
  type NodeChange,
} from "@xyflow/react";
import { useEffect, useMemo, useRef } from "react";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { BLOCK } from "../lib/pipelineLayout";
import { S } from "../lib/store";
import { BlockCard, StartMark } from "./BlockCard";
import { ConnectionLine, type DrawnConnection } from "./ConnectionLine";
import { drawnBlocks, drawnConnections, roomBeside, type Drawn } from "./drawing";
import css from "./drawing.module.css";

const BLOCK_TYPES = { block: BlockCard, start: StartMark };
const CONNECTION_TYPES = { connection: ConnectionLine };
const SMALLEST = 0.15;
const PRO_OPTIONS = { hideAttribution: true };

const WORDS = {
  "node.a11yDescription.default": "Press Enter to read the block.",
  "node.a11yDescription.keyboardDisabled": "Press Enter to read the block.",
  "edge.a11yDescription.default": "Press Enter to read the connection.",
};

type Props = {
  pipeline: Pipeline;
  /** A block's name or a connection's id. */
  selected: string;
  onSelect: (id: string) => void;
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

function Controls({ whole }: { whole: FitViewOptions }) {
  const view = useReactFlow();
  const showAll = () => void view.fitView({ ...whole, minZoom: SMALLEST });
  return (
    <Panel position="bottom-left" className={`${css.controls} nokey`}>
      <Control label="Zoom in" icon={IconPlus} onClick={() => void view.zoomIn()} />
      <Control label="Zoom out" icon={IconMinus} onClick={() => void view.zoomOut()} />
      <Control label="Show the whole pipeline" icon={IconFocusCentered} onClick={showAll} />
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
    const block = view.getNode(selected)?.position;
    const left = block ? block.x * zoom + x + right : 0;
    const top = block ? block.y * zoom + y + down : 0;
    const isSeen =
      left >= 0 &&
      top >= 0 &&
      left <= width - BLOCK.width * zoom &&
      top <= clientHeight - BLOCK.height * zoom;
    if (block && !isSeen) void view.setCenter(block.x + BLOCK.width / 2, block.y + BLOCK.height / 2, { zoom });
    else if (right || down) void view.setViewport({ x: x + right, y: y + down, zoom });
  }, [selected, height]);
  return box;
}

type Changes = (NodeChange<Drawn> | EdgeChange<DrawnConnection>)[];

function View({ pipeline, selected, onSelect }: Props) {
  const scheme = useComputedColorScheme();
  const box = useSteady(selected);
  // A block names its model, and the models can arrive after the pipeline.
  const blocks = useMemo(() => drawnBlocks(pipeline, selected), [pipeline, selected, S.models]);
  const connections = useMemo(() => drawnConnections(pipeline, selected), [pipeline, selected]);
  const whole = useMemo((): FitViewOptions => {
    const { left, right } = roomBeside(blocks, connections);
    // The controls stand at the lower left.
    const padding = { top: "24px", right: `${24 + right}px`, bottom: "56px", left: `${56 + left}px` } as const;
    return { padding, maxZoom: 1, minZoom: SMALLEST };
  }, [blocks, connections]);

  const chooseAmong = (items: { id: string }[], changesOf: (id: string) => Changes) => {
    const chosen = items.find(({ id }) => changesOf(id).some((change) => change.type === "select" && change.selected));
    if (chosen) onSelect(chosen.id);
  };

  return (
    <div ref={box} className={css.canvas}>
      <ReactFlow<Drawn, DrawnConnection>
        nodes={blocks}
        edges={connections}
        nodeTypes={BLOCK_TYPES}
        edgeTypes={CONNECTION_TYPES}
        onNodesChange={(changes) => chooseAmong(blocks, (id) => changes.getForElement(id))}
        onEdgesChange={(changes) => chooseAmong(connections, (id) => changes.getForElement(id))}
        onPaneClick={() => onSelect("")}
        nodesDraggable={false}
        nodesConnectable={false}
        elementsSelectable
        elevateEdgesOnSelect={false}
        deleteKeyCode={null}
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
        <Controls whole={whole} />
      </ReactFlow>
    </div>
  );
}

/** Draws a pipeline: its blocks, their connections and the start of the run. */
export function Canvas(props: Props) {
  return (
    <ReactFlowProvider>
      <View {...props} />
    </ReactFlowProvider>
  );
}
