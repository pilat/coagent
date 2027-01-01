import { useEffect, useRef, useState } from "react";
import { holdRoute } from "../lib/route";

export function useLeaveGuard(dirty: boolean) {
  const [next, setNext] = useState<(() => void) | null>(null);
  const release = useRef(() => {});
  useEffect(() => {
    if (!dirty) return;
    release.current = holdRoute((_route, proceed) => setNext(() => proceed));
    const ask = (event: BeforeUnloadEvent) => event.preventDefault();
    window.addEventListener("beforeunload", ask);
    return () => {
      release.current();
      window.removeEventListener("beforeunload", ask);
    };
  }, [dirty]);
  return {
    asked: next !== null,
    stay: () => setNext(null),
    release: () => release.current(),
    leave: () => {
      release.current();
      next?.();
    },
  };
}
