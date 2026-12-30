import { useEffect, useRef } from "react";

/** ReturnFocus keeps the opener even when an overlay is mounted open and unmounted on close. */
export function ReturnFocus() {
  const target = useRef(typeof document === "undefined" ? null : document.activeElement as HTMLElement | null);
  useEffect(() => () => target.current?.focus({ preventScroll: true }), []);
  return null;
}
