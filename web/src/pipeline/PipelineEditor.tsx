import { create, toJsonString } from "@bufbuild/protobuf";
import { useEffect, useMemo, useRef, useState, type ComponentProps, type KeyboardEvent } from "react";
import { PipelineSchema, PositionSchema, type BlockKind, type Pipeline } from "../gen/coagent/v1/coagent_pb";
import { blockNamed, connectionId } from "../lib/pipeline";
import { addBlock, connect, disconnect, insertBlock, removeBlock, updateBlock, type Asked } from "../lib/pipelineEdits";
import { arranged, placed } from "../lib/pipelineLayout";
import { chatChange } from "../lib/pipelines";
import { go, type Route } from "../lib/route";
import { NewRunButton } from "./run/NewRun";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import { Page } from "../ui/Page";
import { ErrorNote } from "../ui/States";
import { Canvas, type CanvasEdits } from "./Canvas";
import { ChatChange } from "./ChatChange";
import { Invitation, ProblemList, StaleNote } from "./CanvasNotes";
import { ChosenPanel } from "./ChosenPanel";
import { START_ID } from "./drawing";
import { EditorBar } from "./EditorBar";
import css from "./editor.module.css";
import { PipelineTitle } from "./PipelineTitle";
import { useLeaveGuard } from "./useLeaveGuard";
import { usePipelineDraft } from "./usePipelineDraft";
import { focusCanvasItem } from "./focus";
import { RemovePipelineButton } from "./RemovePipeline";

type Added = { pipeline: Pipeline; name: string };

/** Such a field has an undo of its own; a list, a radio button and a switch have none. */
const isTyping = (target: EventTarget | null) =>
  (target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement) &&
  !target.readOnly &&
  !["radio", "checkbox"].includes(target.type);

function useUndoKey(undo: () => void) {
  useEffect(() => {
    const onKey = (event: globalThis.KeyboardEvent) => {
      const pressed = (event.ctrlKey || event.metaKey) && !event.shiftKey && event.code === "KeyZ";
      if (!pressed || isTyping(event.target)) return;
      event.preventDefault();
      undo();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [undo]);
}

type Props = {
  pipeline: Pipeline;
  images?: string[];
  first?: Pipeline;
  chosen?: string;
  back: { label: string; route: Route };
  failed?: ComponentProps<typeof Page>["failed"];
  onRefresh?: () => void;
  onStored: (pipeline: Pipeline) => void;
};

export function PipelineEditor({ pipeline, images, first, chosen = "", back, failed, onRefresh, onStored }: Props) {
  const work = usePipelineDraft(pipeline, first, onRefresh);
  const { draft, change } = work;
  const fromChat = chatChange(work.stored);
  const content = toJsonString(PipelineSchema, draft);
  const drawing = useMemo(() => placed(draft), [content]);
  const [selected, setSelected] = useState(chosen);
  const [fresh, setFresh] = useState("");
  const guard = useLeaveGuard(work.dirty);
  const editor = useRef<HTMLDivElement>(null);
  useUndoKey(work.undo);
  useEffect(() => {
    // What the page itself opens with takes no focus.
    if (!selected || selected === chosen || document.activeElement !== document.body) return;
    const field = editor.current?.querySelector<HTMLElement>("aside :is(input, textarea, select):not(:disabled)");
    (field ?? editor.current?.querySelector<HTMLElement>("aside"))?.focus();
  }, [selected]);
  useEffect(() => {
    if (selected !== fresh) setFresh("");
  }, [selected]);
  // After the guard above, so that it has let the address go.
  useEffect(() => {
    if (work.saved && !work.busy) onStored(work.saved);
  }, [work.saved, work.busy]);

  const take = ({ pipeline: next, name }: Added) => {
    change(next);
    setFresh(name);
    setSelected(name);
  };
  const add = (kind: BlockKind, after: string, asked?: Asked) => {
    const added = addBlock(draft, kind, after, asked);
    take(added);
    // A condition without a text must be completed before the block matters.
    if (asked?.test && !asked.test.against) setSelected(connectionId({ from: after, to: added.name }));
  };
  const insert = (kind: BlockKind, connection: string) => take(insertBlock(draft, kind, connection));
  const join = (from: string, to: string, asked?: Asked) => {
    const { pipeline: next, limited } = connect(draft, from, to, asked);
    change(next);
    // A limit that nobody typed is shown at once, and so is a condition without a text.
    const unfinished = asked?.test && !asked.test.against ? connectionId({ from, to }) : "";
    if (limited || unfinished) setSelected(unfinished || limited);
  };
  const remove = (id: string) => {
    if (id === START_ID) return;
    const connection =
      draft.connections.find(({ from, to }) => to === id && from !== id) ??
      draft.connections.find((way) => connectionId(way) === id);
    const next = connection?.from || START_ID;
    setSelected("");
    change(blockNamed(draft, id) ? removeBlock(draft, id) : disconnect(draft, id));
    requestAnimationFrame(() => focusCanvasItem(next, editor.current));
  };
  const move = (name: string, x: number, y: number, gesture?: number) => {
    const position = create(PositionSchema, { x: Math.round(x), y: Math.round(y) });
    change(updateBlock(draft, name, { position }), gesture === undefined ? undefined : `move ${name} ${gesture}`);
  };
  const edits: CanvasEdits = {
    after: add,
    into: insert,
    onConnect: join,
    onDelete: remove,
    onMove: move,
    onArrange: () => change(arranged(draft)),
  };
  // Enter on a chosen block goes on into its settings, and Escape there comes back to the block.
  const onKeyDown = (event: KeyboardEvent) => {
    const target = event.target as HTMLElement;
    const card = target.closest<HTMLElement>(".react-flow__node");
    if (event.key === "Enter" && target === card && card.dataset.id === selected) {
      editor.current?.querySelector<HTMLElement>("aside :is(input, button[aria-expanded])")?.focus();
    }
    // Mantine marks the field of an open list, which Escape closes first.
    const isListOpen = target.getAttribute("data-mantine-stop-propagation") === "true";
    if (event.key === "Escape" && target.closest("aside") && !isListOpen && !event.defaultPrevented) {
      focusCanvasItem(selected, editor.current);
      setSelected("");
    }
  };

  return (
    <Page
      title={draft.name}
      heading={<PipelineTitle name={draft.name} disabled={work.busy} onRename={(name) => change({ ...draft, name })} />}
      back={back}
      failed={failed}
      actions={
        work.stored.id ? (
          <>
            <NewRunButton only={work.stored} disabled={work.dirty || work.busy} />
            <RemovePipelineButton
              pipeline={work.stored}
              disabled={work.busy}
              withLabel
              onRefresh={onRefresh}
              onRemoved={() => {
                guard.release();
                go(back.route);
              }}
            />
          </>
        ) : <NewRunButton disabled only={work.stored} />
      }
      fill
    >
      <div ref={editor} className={css.editor} onKeyDown={onKeyDown} onBlur={work.settle}>
        <EditorBar work={work} onStart={() => setSelected(START_ID)} />
        {work.error ? <ErrorNote className={css.note}>{work.error}</ErrorNote> : null}
        {work.stale ? <StaleNote byChat={!!fromChat} onLoad={work.discard} onKeep={work.keep} /> : fromChat ? (
          <div className={css.chatChange}><ChatChange work={work} change={fromChat} /></div>
        ) : null}
        {!work.stale && work.problems.length ? (
          <ProblemList problems={work.problems} old={work.problemsOld} onSelect={setSelected} />
        ) : null}
        <div className={css.work} inert={work.busy}>
          <Canvas
            pipeline={drawing}
            selected={selected}
            onSelect={setSelected}
            onLeave={(id) => setSelected((now) => (now === id ? "" : now))}
            edits={edits}
            problems={work.problemsOld ? [] : work.problems}
          >
            {draft.blocks.length ? null : <Invitation />}
          </Canvas>
          <ChosenPanel
            work={work}
            images={images}
            selected={selected}
            fresh={fresh === selected}
            onSelect={setSelected}
            onRemove={remove}
            onAdd={add}
            onInsert={insert}
            onConnect={join}
          />
        </div>
        <ConfirmDialog
          opened={guard.asked}
          title="Leave without saving?"
          confirm="Leave without saving"
          destructive
          onConfirm={guard.leave}
          onClose={guard.stay}
        >
          Your changes to {draft.name} are not saved. They are lost when you leave.
        </ConfirmDialog>
      </div>
    </Page>
  );
}
