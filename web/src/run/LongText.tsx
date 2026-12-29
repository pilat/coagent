import { UnstyledButton } from "@mantine/core";
import { useLayoutEffect, useRef, useState } from "react";
import { Copy } from "../ui/Values";
import css from "./call.module.css";

/** Text of any length under its name: past a height it scrolls by itself until all of it is asked for. */
export function LongText({ name, text }: { name: string; text: string }) {
  const box = useRef<HTMLPreElement>(null);
  const [long, setLong] = useState(false);
  const [whole, setWhole] = useState(false);

  useLayoutEffect(() => {
    const el = box.current;
    if (el && !whole) setLong(el.scrollHeight > el.clientHeight);
  }, [text, whole]);

  return (
    <div>
      <div className={css.label}>
        <span>{name}</span>
        {long ? (
          <UnstyledButton className={css.whole} onClick={() => setWhole(!whole)}>
            {whole ? "Show less" : "Show all"}
          </UnstyledButton>
        ) : null}
        <Copy value={text} label={`Copy ${name}`} className={css.copy} />
      </div>
      <pre
        ref={box}
        className={css.text}
        data-whole={whole || undefined}
        tabIndex={long && !whole ? 0 : undefined}
        role={long && !whole ? "region" : undefined}
        aria-label={long && !whole ? name : undefined}
      >
        {text}
      </pre>
    </div>
  );
}
