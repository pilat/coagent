import { useRef, useState } from "react";
import type { OutputRow } from "../gen/coagent/v1/coagent_pb";
import { handleApiError } from "../lib/client";
import { downloadFile } from "../lib/download";
import { outputSize } from "./Processes";
import { Rail, railStyle } from "./Rail";

export function FileRow({ row, at, name }: { row: OutputRow; at: string; name: string }) {
  const running = useRef(false);
  const [done, setDone] = useState<bigint | null>(null);
  const [error, setError] = useState("");
  const file = row.file!;
  async function download() {
    if (running.current) return;
    running.current = true;
    setDone(0n);
    setError("");
    try {
      await downloadFile(row.sessionId, row.id, name, setDone);
    } catch (e) {
      setError(handleApiError(e));
    } finally {
      running.current = false;
      setDone(null);
    }
  }
  return (
    <div className="row k-file" style={railStyle}>
      <Rail />
      <div className="bd">
        <div className="sent-file">
          <b>📎 {name}</b><span>{outputSize(file.sizeBytes)}</span>
          <button type="button" className="lnk" disabled={done !== null} onClick={() => void download()}>
            {done === null ? "Download" : `${outputSize(done)} / ${outputSize(file.sizeBytes)}`}
          </button>
          {at ? <time>{at}</time> : null}
        </div>
        {error ? <p className="err" role="alert">{error}</p> : null}
      </div>
    </div>
  );
}
