import { useEffect, useRef } from "react";

/** ReturnFocus keeps the opener even when an overlay is mounted open and unmounted on close. */
export function ReturnFocus() {
  const target = useRef(typeof document === "undefined" ? null : document.activeElement as HTMLElement | null);
  useEffect(
    () => () => {
      const active = document.activeElement;
      // The exit animation can finish after the user has focused another control.
      if (!active?.isConnected || active === document.body) target.current?.focus({ preventScroll: true });
    },
    [],
  );
  return null;
}
