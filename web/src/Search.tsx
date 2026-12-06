import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { closeSearch, searchHits, type Hit } from "./lib/navstate";
import { useStore } from "./lib/store";

function hl(t: string, q: string) {
  const i = q ? t.toLowerCase().indexOf(q.toLowerCase()) : -1;
  if (i < 0) return t;
  return (
    <>
      {t.slice(0, i)}
      <mark>{t.slice(i, i + q.length)}</mark>
      {t.slice(i + q.length)}
    </>
  );
}

/** The prototype's search panel, names only: sessions, loaded subagents and projects. */
export function SearchPanel({ phone }: { phone: boolean }) {
  useStore();
  const [q, setQ] = useState("");
  const [i, setI] = useState(0);
  const inp = useRef<HTMLInputElement>(null);
  const lst = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState({ left: 72, top: 16 });
  useLayoutEffect(() => {
    if (phone) return;
    const r = document.querySelector(".sb .find")?.getBoundingClientRect();
    setPos(
      r && r.width
        ? { left: Math.max(16, Math.min(r.left, window.innerWidth - 576)), top: r.top }
        : { left: Math.max(16, (window.innerWidth - 560) / 2), top: 56 },
    );
  }, [phone]);
  useEffect(() => inp.current?.focus(), []);
  const items = searchHits(q.trim());
  const at = Math.min(i, Math.max(0, items.length - 1));
  useEffect(() => {
    lst.current?.querySelector(".sp-r.on")?.scrollIntoView({ block: "nearest" });
  }, [at]);
  const run = (h: Hit) => {
    closeSearch();
    h.run();
  };
  const key = (e: React.KeyboardEvent) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setI(Math.min(items.length - 1, at + 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setI(Math.max(0, at - 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      if (items[at]) run(items[at]);
    }
  };
  let last: string | null = null;
  return (
    <div
      className={"sp-ov" + (phone ? " ph-full" : "")}
      onPointerDown={(e) => {
        if (e.target === e.currentTarget) closeSearch();
      }}
    >
      <div className="spn" role="dialog" aria-label="Search" style={phone ? undefined : { left: pos.left, top: pos.top }}>
        <div className="sp-f">
          {phone ? (
            <button className="back" type="button" onClick={closeSearch} aria-label="Close search">
              ‹
            </button>
          ) : (
            <span className="fi">
              <svg width="15" height="15" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
                <circle cx="9" cy="9" r="5.5" />
                <path d="M13 13l4 4" />
              </svg>
            </span>
          )}
          <input
            ref={inp}
            value={q}
            autoComplete="off"
            spellCheck={false}
            placeholder="Search projects, sessions, subagents…"
            aria-label="Search by name"
            role="combobox"
            aria-expanded="true"
            aria-controls="sp-list"
            aria-activedescendant={items[at] ? "sp-" + at : undefined}
            onChange={(e) => {
              setQ(e.target.value);
              setI(0);
            }}
            onKeyDown={key}
          />
          {phone ? null : <kbd>Esc</kbd>}
        </div>
        <div className="sp-l" id="sp-list" role="listbox" ref={lst}>
          {items.map((it, k) => {
            const first = it.sec !== last;
            last = it.sec;
            return (
              <button
                key={it.key}
                id={"sp-" + k}
                type="button"
                role="option"
                aria-selected={k === at}
                className={"sp-r" + (k === at ? " on" : "") + (first && k ? " first" : "")}
                onMouseMove={() => {
                  if (k !== at) setI(k);
                }}
                onClick={() => run(it)}
              >
                <span className="sp-s">{first ? it.sec : ""}</span>
                {it.cls ? (
                  <span className={"sp-c " + it.cls}>
                    <i className="lamp" />
                  </span>
                ) : (
                  <span className="sp-c">
                    <i className={"sp-p k-" + it.proj} />
                  </span>
                )}
                <span className="sp-n">{hl(it.name, q.trim())}</span>
                <span className="sp-x">{it.ctx}</span>
                <span className={"sp-w " + (it.cls ?? "")}>{it.right}</span>
              </button>
            );
          })}
          {items.length ? null : <p className="none">{q.trim() ? "Nothing by that name." : "Nothing to show yet."}</p>}
        </div>
      </div>
    </div>
  );
}
