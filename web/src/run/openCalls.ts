import { createContext, useMemo, useState } from "react";

type OpenCalls = {
  open: ReadonlySet<string>;
  /** The call in the address; "" when it names none. */
  addressed: string;
  toggle: (key: string) => void;
};

/** The calls that are read in place, in every conversation of the run. */
export const OpenCalls = createContext<OpenCalls>({ open: new Set(), addressed: "", toggle: () => {} });

/** Call ids repeat between sessions, so the session that made the call counts too. */
export const callKey = (owner: bigint | string, id: string) => `${owner}/${id}`;

function flipped(open: ReadonlySet<string>, key: string): Set<string> {
  const next = new Set(open);
  if (!next.delete(key)) next.add(key);
  return next;
}

/** Calls stay open as long as the page does; `onLeave` runs when the call in the address is closed. */
export function useOpenCalls(addressed: string, onLeave: () => void): OpenCalls {
  const [held, setHeld] = useState(() => ({ addressed, open: new Set(addressed ? [addressed] : []) }));
  // Set while drawing, so that the call is on the page when its conversation looks for it.
  if (held.addressed !== addressed) {
    setHeld({ addressed, open: addressed ? new Set(held.open).add(addressed) : held.open });
  }
  // The page is redrawn every second; a new object would redraw every call with it.
  return useMemo(() => {
    const toggle = (key: string) => {
      setHeld((now) => ({ ...now, open: flipped(now.open, key) }));
      if (key === addressed) onLeave();
    };
    return { open: held.open, addressed, toggle };
  }, [held.open, addressed]);
}
