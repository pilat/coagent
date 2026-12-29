import { useEffect, useLayoutEffect, useRef, useState } from "react";

const NEAR_END = 64;

/** Read after layout: state from before an opening scroll can still say the reader is at the end. */
export function atEndOf(box: HTMLElement): boolean {
  return box.scrollHeight - box.scrollTop - box.clientHeight < NEAR_END;
}

// Anchoring the far-off top shifts the reader when only trailing padding is visible.
function onlyItsEnd(element: Element): boolean {
  const words = (node: Node) => node.nodeName === "#text" && !!node.nodeValue?.trim();
  return element.children.length > 0 && ![...element.childNodes].some(words);
}

function firstInView(box: HTMLElement) {
  const top = box.getBoundingClientRect().top;
  // Marked elements can stay connected while the conversation around them moves.
  const inView = (parent: Element) => [...parent.children].find(
    (c) => c.tagName !== "svg" && !c.hasAttribute("data-no-anchor") && c.getBoundingClientRect().bottom > top,
  );
  let element = inView(box);
  for (let inner = element; inner; inner = inView(inner)) element = inner;
  if (!element) return undefined;
  const edge = onlyItsEnd(element) ? "bottom" : "top";
  return { element, edge, offset: element.getBoundingClientRect()[edge] - top } as const;
}

/** Keeps a log at its end, or its first visible element in place while anything above or under it opens or closes.
 * The scroller disables overflow anchoring and has one child; drawn lists every content change that should follow. */
export function useFollowEnd(first: string, drawn: readonly unknown[]) {
  const box = useRef<HTMLDivElement>(null);
  const held = useRef({ first, atEnd: true, height: 0, below: 0, view: undefined as ReturnType<typeof firstInView> });
  const [atEnd, setAtEnd] = useState(false);

  /** Takes the present place as the reader's. */
  const hold = () => {
    const el = box.current;
    if (!el) return;
    held.current.height = el.scrollHeight;
    held.current.below = el.scrollHeight - el.scrollTop;
    held.current.view = firstInView(el);
    held.current.atEnd = atEndOf(el);
    setAtEnd(held.current.atEnd);
  };

  const restore = (el: HTMLElement) => {
    const { view } = held.current;
    if (!view?.element.isConnected) return;
    const offset = view.element.getBoundingClientRect()[view.edge] - el.getBoundingClientRect().top;
    el.scrollTop += offset - view.offset;
  };

  const toEnd = () => {
    const el = box.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
    held.current.atEnd = true;
    setAtEnd(true);
  };

  const onScroll = () => {
    const el = box.current;
    if (!el) return;
    // A log that got shorter is scrolled by the browser, before the observer below hears of it.
    if (el.scrollHeight !== held.current.height) restore(el);
    hold();
  };

  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    if (held.current.atEnd) el.scrollTop = el.scrollHeight;
    else if (held.current.view?.element.isConnected) restore(el);
    else if (held.current.first !== first) el.scrollTop = el.scrollHeight - held.current.below;
    held.current.first = first;
    hold();
  }, [first, ...drawn]);

  // The message box grows, and a fold or a call opens or gets its result, without a new block.
  useEffect(() => {
    const el = box.current;
    if (!el?.firstElementChild) return;
    const resized = new ResizeObserver((changed) => {
      if (held.current.atEnd && changed.some((entry) => entry.target === el)) el.scrollTop = el.scrollHeight;
      else restore(el);
      hold();
    });
    // A scrollbar narrowing the content box must not make an opened call follow the end.
    resized.observe(el, { box: "border-box" });
    resized.observe(el.firstElementChild);
    return () => resized.disconnect();
  }, []);

  return { box, atEnd, onScroll, hold, toEnd };
}
