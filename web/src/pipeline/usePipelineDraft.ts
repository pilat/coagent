import { useRef, useState } from "react";
import type { Pipeline, PipelineProblem } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, pipelines } from "../lib/client";
import { isSamePipeline, mistakes, savedForm } from "../lib/pipelineEdits";
import { holdPipeline, refreshPipelines } from "../lib/pipelines";
import { emit, S } from "../lib/store";

type Edited = { pipeline: Pipeline; base: bigint };

type Work = {
  edited: Edited | null;
  past: (Edited | null)[];
  last: string;
};

const UNCHANGED: Work = { edited: null, past: [], last: "" };

const after = ({ edited, past, last }: Work, next: Edited | null, kind = ""): Work => ({
  edited: next,
  past: kind && kind === last ? past : [...past, edited],
  last: kind,
});

export function usePipelineDraft(listed: Pipeline, first?: Pipeline, onRefresh?: () => void) {
  const accepted = useRef<Pipeline | null>(null);
  const saving = useRef(false);
  const stored = accepted.current && accepted.current.revision > listed.revision ? accepted.current : listed;
  const [work, setWork] = useState<Work>({ ...UNCHANGED, edited: first ? { pipeline: first, base: 0n } : null });
  const [refused, setRefused] = useState({ problems: [] as PipelineProblem[], old: false });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState<Pipeline | null>(null);

  const { edited } = work;
  const draft = edited?.pipeline ?? stored;
  const dirty = !!edited && !isSamePipeline(edited.pipeline, stored);
  const stale = dirty && edited.base !== stored.revision;

  const change = (pipeline: Pipeline, kind?: string) => {
    const base = dirty ? edited.base : stored.revision;
    setWork((now) => after(now, { pipeline, base }, kind));
    setSaved(null);
    setError("");
    setRefused((now) => ({ ...now, old: true }));
  };

  /** Ends what is being typed: the next change is a step of its own. */
  const settle = () => setWork((now) => (now.last ? { ...now, last: "" } : now));

  const undo = () => {
    if (saving.current || !work.past.length) return;
    setWork(({ past }) => ({ edited: past.at(-1) ?? null, past: past.slice(0, -1), last: "" }));
    setRefused((now) => ({ ...now, old: true }));
  };

  const discard = () => {
    const reset = first && !stored.id ? { pipeline: first, base: 0n } : null;
    setWork((now) => after(now, reset));
    setRefused((now) => ({ ...now, old: true }));
    setError("");
  };

  const keep = () => {
    if (!edited) return;
    const withCurrentBase = (step: Edited | null) => (step ? { ...step, base: stored.revision } : null);
    setWork({ ...work, edited: withCurrentBase(edited), past: work.past.map(withCurrentBase) });
    setError("");
  };

  const store = async (document: Pipeline) => {
    const answer = await pipelines.savePipeline({
      workDir: listed.workDir,
      pipeline: savedForm(document),
    });
    setRefused({ problems: answer.problems, old: false });
    if (!answer.pipeline) return;
    const pipeline = { ...answer.pipeline, workDir: listed.workDir };
    accepted.current = pipeline;
    holdPipeline(pipeline);
    setWork(UNCHANGED);
    setSaved(pipeline);
    emit();
  };

  const send = async (document: Pipeline) => {
    if (saving.current) return;
    saving.current = true;
    setError("");
    const found = mistakes(document);
    if (found.length) {
      setRefused({ problems: found, old: false });
      saving.current = false;
      return;
    }
    setBusy(true);
    try {
      await store(document);
    } catch (err) {
      setError(handleApiError(err));
    }
    onRefresh?.();
    await refreshPipelines(S.projects);
    emit();
    setBusy(false);
    saving.current = false;
  };

  const save = async () => {
    if (!dirty || stale || (!draft.id && accepted.current?.id)) return;
    await send({ ...draft, revision: edited?.base ?? stored.revision });
  };

  const restore = async () => {
    if (!dirty && stored.previous) await send(stored.previous);
  };

  return {
    stored,
    draft,
    dirty,
    stale,
    busy,
    saved,
    problems: refused.problems,
    problemsOld: refused.old,
    error: stale ? "" : error,
    canUndo: work.past.length > 0,
    change,
    settle,
    undo,
    discard,
    keep,
    save,
    restore,
  };
}

export type PipelineDraft = ReturnType<typeof usePipelineDraft>;
