import { useRef, useState } from "react";
import type { Pipeline } from "../../gen/coagent/v1/coagent_pb";
import { handleApiError } from "../../lib/client";
import { go } from "../../lib/route";
import { runStart } from "../../lib/startRun";

export function useRunLaunch(onClose: () => void) {
  const [start] = useState(runStart);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const pending = useRef(false);
  const edit = () => {
    start.change();
    setError("");
  };
  const send = async (pipeline: Pipeline, inputs: Record<string, string>) => {
    if (pending.current) return;
    pending.current = true;
    setBusy(true);
    setError("");
    try {
      const result = await start.send(pipeline, inputs);
      if (result.changed) {
        setError("The pipeline changed. Review these inputs before starting it.");
        return result;
      }
      if (result.remaining) {
        start.change();
        setError("This pipeline was removed.");
        return result;
      }
      onClose();
      go({ page: "run", id: result.id, pane: null });
    } catch (reason) {
      setError(handleApiError(reason));
    } finally {
      pending.current = false;
      setBusy(false);
    }
  };
  return { busy, error, edit, send };
}
