import { useState, type DependencyList } from "react";
import { handleApiError, isAbort } from "../lib/client";
import { useReread } from "../lib/useReread";

/** Live reads keep the usual polling and retries; a non-live read reports its result or failure once. */
export function useRunRead(read: (signal: AbortSignal) => Promise<boolean>, deps: DependencyList, live: boolean): string {
  const [onceError, setOnceError] = useState("");
  const error = useReread(async (signal) => {
    try {
      const again = await read(signal);
      if (!signal.aborted) setOnceError("");
      return live && again;
    } catch (err) {
      if (live) throw err;
      if (!signal.aborted && !isAbort(err)) setOnceError(handleApiError(err));
      return false;
    }
  }, [...deps, live]);
  return error || onceError;
}
