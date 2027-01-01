export function focusCanvasItem(
  id: string,
  root: ParentNode | null = typeof document === "undefined" ? null : document,
) {
  root?.querySelector<HTMLElement>(`.react-flow [data-id="${id}"]`)?.focus();
}
