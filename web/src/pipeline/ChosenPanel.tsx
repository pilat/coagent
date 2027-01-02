import { BlockKind } from "../gen/coagent/v1/coagent_pb";
import { blockNamed, connectionId } from "../lib/pipeline";
import { renameBlock, updateBlock, updateConnection, type Asked } from "../lib/pipelineEdits";
import { START } from "../lib/pipelineWays";
import { BlockPanel } from "./BlockPanel";
import { ConnectionPanel } from "./ConnectionPanel";
import { START_ID } from "./drawing";
import { StartPanel } from "./StartPanel";
import type { PipelineDraft } from "./usePipelineDraft";
import { WhatFollows } from "./WhatFollows";
import { KINDS } from "./kinds";
import { PanelBeside } from "../ui/SidePanel";
import { focusCanvasItem } from "./focus";

type Props = {
  work: PipelineDraft;
  images?: string[];
  selected: string;
  fresh: boolean;
  onSelect: (id: string) => void;
  onRemove: (id: string) => void;
  onAdd: (kind: BlockKind, after: string, asked: Asked) => void;
  onInsert: (kind: BlockKind, connection: string) => void;
  onConnect: (from: string, to: string, asked: Asked) => void;
};

export function ChosenPanel(props: Props) {
  const { work, images, selected, fresh, onSelect, onRemove, onAdd, onInsert, onConnect } = props;
  const { draft, change } = work;
  const problems = work.problemsOld ? [] : work.problems;
  const close = () => {
    focusCanvasItem(selected);
    onSelect("");
  };
  const follows = (from: string) => (
    <WhatFollows
      pipeline={draft}
      from={from}
      onOpen={onSelect}
      onAddBlock={(kind, asked) => onAdd(kind, from, asked)}
      onConnect={(to, asked) => onConnect(from, to, asked)}
    />
  );

  if (selected === START_ID) {
    return (
      <StartPanel
        pipeline={draft}
        stored={work.stored}
        images={images}
        onChange={change}
        problems={problems.filter(({ block, connectionTo }) => !block && !connectionTo)}
        onClose={close}
      >
        {follows(START)}
      </StartPanel>
    );
  }

  const connection = draft.connections.find((c) => connectionId(c) === selected);
  if (connection) {
    return (
      <ConnectionPanel
        key={selected}
        pipeline={draft}
        connection={connection}
        problems={problems.filter(
          ({ block, connectionTo }) => block === connection.from && connectionTo === connection.to,
        )}
        onChange={(next, kind) => change(updateConnection(draft, selected, next), kind && `${kind} ${selected}`)}
        onInsert={(kind) => onInsert(kind, selected)}
        onRemove={() => onRemove(selected)}
        onClose={close}
      />
    );
  }

  const block = blockNamed(draft, selected);
  if (!block) return null;
  if (!KINDS.some(({ kind }) => kind === block.kind)) {
    return (
      <PanelBeside title={block.name} onClose={close}>
        {block.kind === BlockKind.GROUP
          ? `${block.name} is a group. The project's chat can change it.`
          : `This client cannot edit ${block.name}: unknown block kind ${block.kind}.`}
      </PanelBeside>
    );
  }
  const { name } = block;
  return (
    <BlockPanel
      // Its place in the list outlives a new name.
      key={draft.blocks.indexOf(block)}
      pipeline={draft}
      block={block}
      stored={blockNamed(work.stored, name)}
      problems={problems.filter((problem) => problem.block === name)}
      fresh={fresh}
      onChange={(next, kind) => change(updateBlock(draft, name, next), kind && `${kind} ${name}`)}
      onRename={(next) => {
        change(renameBlock(draft, name, next));
        onSelect(next);
      }}
      onDelete={() => onRemove(name)}
      onClose={close}
    >
      {follows(name)}
    </BlockPanel>
  );
}
