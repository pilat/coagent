import { useContext, useEffect, useLayoutEffect, useRef, type RefObject } from "react";
import { OpenCalls } from "./openCalls";

const ROOM_ABOVE = 24;
const ROOM_BELOW = 120;

/** Brings the call in the address into view once, reading earlier pages of its conversation until it is drawn. */
export function useAddressedCall(
  box: RefObject<HTMLElement | null>,
  owner: string,
  items: readonly unknown[],
  hold: () => void,
  loadEarlier: (() => void) | null,
) {
  const { addressed } = useContext(OpenCalls);
  const wanted = addressed.startsWith(`${owner}/`) ? addressed : "";
  const shown = useRef("");

  useLayoutEffect(() => {
    const el = box.current;
    if (!el || shown.current === wanted) return;
    const call = wanted ? el.querySelector(`[data-call="${CSS.escape(wanted)}"]`) : null;
    if (wanted && !call) return;
    shown.current = wanted;
    if (!call) return;
    const top = call.getBoundingClientRect().top - el.getBoundingClientRect().top;
    if (top < 0 || top > el.clientHeight - ROOM_BELOW) el.scrollTop += top - ROOM_ABOVE;
    // Also for a call in view: its fold may have opened just above, and that must not move it again.
    hold();
  }, [wanted, items]);

  useEffect(() => {
    if (shown.current !== wanted) loadEarlier?.();
  }, [wanted, items, loadEarlier]);
}
