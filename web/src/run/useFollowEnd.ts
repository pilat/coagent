import { useEffect, useLayoutEffect, useRef, useState } from "react";

const NEAR_END = 64;

function firstInView(box: HTMLElement) {
  const top = box.getBoundingClientRect().top;
  const inView = (parent: Element) => [...parent.children].find((c) => c.getBoundingClientRect().bottom > top);
  let element = inView(box);
  for (let inner = element; inner; inner = inView(inner)) element = inner;
  return element && { element, offset: element.getBoundingClientRect().top - top };
}

// A tall answer or open fold can fill the view; anchoring its innermost element survives rewrapping.
export function useFollowEnd(first: string, drawn: readonly unknown[]) {
  const box = useRef<HTMLDivElement>(null);
  const held = useRef({ first, atEnd: true, below: 0, view: undefined as ReturnType<typeof firstInView> });
  const [atEnd, setAtEnd] = useState(true);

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
    held.current.atEnd = held.current.below - el.clientHeight < NEAR_END;
    setAtEnd(held.current.atEnd);
  };

  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    if (held.current.atEnd) el.scrollTop = el.scrollHeight;
    else if (held.current.first !== first) el.scrollTop = el.scrollHeight - held.current.below;
    held.current.first = first;
    remember(el);
  }, [first, ...drawn]);

  // The input box grows, a pane narrows the log and a fold opens without a new block.
  useEffect(() => {
    const el = box.current;
    if (!el?.firstElementChild) return;
    const resized = new ResizeObserver(() => {
      const { atEnd, view } = held.current;
      if (atEnd) {
        el.scrollTop = el.scrollHeight;
      } else if (view?.element.isConnected) {
        const offset = view.element.getBoundingClientRect().top - el.getBoundingClientRect().top;
        el.scrollTop += offset - view.offset;
      }
      remember(el);
    });
    resized.observe(el);
    resized.observe(el.firstElementChild);
    return () => resized.disconnect();
  }, []);

  return { box, atEnd, onScroll, toEnd };
}
