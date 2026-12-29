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
  const inView = (parent: Element) => [...parent.children].find((c) => c.getBoundingClientRect().bottom > top);
  let element = inView(box);
  for (let inner = element; inner; inner = inView(inner)) element = inner;
  if (!element) return undefined;
  const edge = onlyItsEnd(element) ? "bottom" : "top";
  return { element, edge, offset: element.getBoundingClientRect()[edge] - top } as const;
}

/** Keeps a log at its end or its innermost visible element in place on prepends and rewrapping.
 * The scroller disables overflow anchoring and has one child; drawn lists every content change that should follow. */
export function useFollowEnd(first: string, drawn: readonly unknown[]) {
  const box = useRef<HTMLDivElement>(null);
  const held = useRef({ first, atEnd: true, below: 0, view: undefined as ReturnType<typeof firstInView> });
  const [atEnd, setAtEnd] = useState(false);

  const remember = (el: HTMLElement) => {
    held.current.below = el.scrollHeight - el.scrollTop;
    held.current.view = firstInView(el);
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
    remember(el);
    held.current.atEnd = atEndOf(el);
    setAtEnd(held.current.atEnd);
  };

  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    if (held.current.atEnd) el.scrollTop = el.scrollHeight;
    else if (held.current.first !== first) el.scrollTop = el.scrollHeight - held.current.below;
    held.current.first = first;
    onScroll();
  }, [first, ...drawn]);

  // The input box grows, a pane narrows the log and a fold opens without a new block.
  useEffect(() => {
    const el = box.current;
    if (!el?.firstElementChild) return;
    const resized = new ResizeObserver((changed) => {
      const { atEnd, view } = held.current;
      if (atEnd && changed.some((entry) => entry.target === el)) {
        el.scrollTop = el.scrollHeight;
      } else if (!atEnd && view?.element.isConnected) {
        const offset = view.element.getBoundingClientRect()[view.edge] - el.getBoundingClientRect().top;
        el.scrollTop += offset - view.offset;
      }
      onScroll();
    });
    resized.observe(el);
    resized.observe(el.firstElementChild);
    return () => resized.disconnect();
  }, []);

  return { box, atEnd, onScroll, toEnd };
}
