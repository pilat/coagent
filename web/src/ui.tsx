import { useEffect, useRef, useState } from "react";

function useOutside(open: boolean, close: () => void) {
  const ref = useRef<HTMLSpanElement>(null);
  useEffect(() => {
    if (!open) return;
    const down = (e: PointerEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) close();
    };
    const key = (e: KeyboardEvent) => e.key === "Escape" && close();
    document.addEventListener("pointerdown", down);
    document.addEventListener("keydown", key);
    return () => {
      document.removeEventListener("pointerdown", down);
      document.removeEventListener("keydown", key);
    };
  }, [open, close]);
  return ref;
}

/** A small opaque menu behind a ⋯ button; Esc and an outside press close it. */
export function Menu({ label, items, cls }: { label: string; items: [string, () => void][]; cls?: string }) {
  const [o, setO] = useState(false);
  const ref = useOutside(o, () => setO(false));
  return (
    <span className={"mn" + (cls ? " " + cls : "")} ref={ref}>
      <button type="button" className="more" aria-label={label} aria-haspopup="menu" aria-expanded={o} onClick={() => setO(!o)}>
        ⋯
      </button>
      {o ? (
        <span className="mn-p" role="menu">
          {items.map(([t, f]) => (
            <button
              key={t}
              role="menuitem"
              type="button"
              onClick={() => {
                setO(false);
                f();
              }}
            >
              {t}
            </button>
          ))}
        </span>
      ) : null}
    </span>
  );
}

/** The coagent-created worktree a root runs in, on its row under the repository's project. */
export function WorktreeChip({ name }: { name: string }) {
  return (
    <code className="br" title={"In worktree " + name}>
      {name}
    </code>
  );
}

/** A slot: a button that shows its value and opens a list of choices. */
export function Pick({ v, opts, label, onPick }: { v: string; opts: { v: string; t: string }[]; label: string; onPick: (v: string) => void }) {
  const [o, setO] = useState(false);
  const ref = useOutside(o, () => setO(false));
  const cur = opts.find((x) => x.v === v);
  return (
    <span className="pk" ref={ref}>
      <button type="button" className="slot" aria-haspopup="listbox" aria-expanded={o} onClick={() => setO(!o)}>
        <span>{cur ? cur.t : label}</span>
        <i className="car">▾</i>
      </button>
      {o ? (
        <span className="pk-p" role="listbox" aria-label="Model">
          {opts.map((x) => (
            <button
              key={x.v}
              type="button"
              role="option"
              aria-selected={x.v === v}
              className={x.v === v ? "on" : ""}
              onClick={() => {
                setO(false);
                if (x.v !== v) onPick(x.v);
              }}
            >
              <span>{x.t}</span>
            </button>
          ))}
        </span>
      ) : null}
    </span>
  );
}
