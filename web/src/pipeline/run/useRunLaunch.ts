import { useLayoutEffect, useRef, useState } from "react";
import type { Pipeline } from "../../gen/coagent/v1/coagent_pb";
import { handleApiError } from "../../lib/client";
import { go } from "../../lib/route";
import { runStart } from "../../lib/startRun";

export function useRunLaunch(onClose: () => void) {
  const [start] = useState(runStart);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [review, setReview] = useState(false);
  const pending = useRef<"sending" | "review" | null>(null);
  const mounted = useRef(false);
  useLayoutEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const reviewed = () => {
    if (!review) return;
    pending.current = null;
    setReview(false);
    setError("");
  };
  const edit = () => {
    start.change();
    if (pending.current === "review") reviewed();
    else setError("");
  };
  const send = async (pipeline: Pipeline, inputs: Record<string, string>, stillHere = () => true) => {
    if (pending.current) return;
    pending.current = "sending";
    setBusy(true);
    setError("");
    try {
      const result = await start.send(pipeline, inputs);
      if (!mounted.current) return;
      if (result.id === undefined) {
        if (!stillHere()) return;
        pending.current = "review";
        start.change();
        setReview(true);
        setError(result.changed ? "The pipeline changed. Review these inputs before starting it." : "This pipeline was removed.");
        return result;
      }
      onClose();
      go({ page: "run", id: result.id, pane: null });
    } catch (reason) {
      if (mounted.current) setError(handleApiError(reason));
    } finally {
      if (pending.current === "sending") pending.current = null;
      if (mounted.current) setBusy(false);
    }
  };
  return { busy, error, review, reviewed, edit, send };
}
