import { useEffect, useState, type DependencyList } from "react";
import { handleApiError, isAbort, isRefusal } from "./client";

const GAP = 4000;

export function useReread(read: (signal: AbortSignal) => Promise<boolean>, deps: DependencyList): string {
  const [error, setError] = useState("");
  useEffect(() => {
    let dead = false;
    let timer = 0;
    let delay = GAP;
    const abort = new AbortController();
    const load = async () => {
      try {
        const again = await read(abort.signal);
        if (dead) return;
        setError("");
        delay = GAP;
        if (again) timer = window.setTimeout(load, GAP);
      } catch (e) {
        if (dead || isAbort(e)) return;
        setError(handleApiError(e));
        if (!isRefusal(e)) {
          timer = window.setTimeout(load, delay);
          delay = Math.min(delay * 2, 15000);
        }
      }
    };
    void load();
    return () => {
      dead = true;
      abort.abort();
      window.clearTimeout(timer);
    };
  }, deps);
  return error;
}
