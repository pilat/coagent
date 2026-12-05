import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";
import type { OutputRow } from "../gen/coagent/v1/coagent_pb";
import type { RootState } from "../lib/store";
import { Fold } from "./Fold";
import { Dock, Gutter } from "./Gutter";
import type { Item } from "./items";
import { DayRow, EndRow, InRow, NewRow, OutRow, YouRow } from "./Rows";

type Props = {
  list: Item[];
  rootKey: string;
  sid: bigint;
  st: RootState;
  ended: boolean;
  loading: boolean;
  earlier: boolean;
  loadingEarlier: boolean;
  onEarlier: () => void;
  error: string | null;
  last?: OutputRow;
  phone: boolean;
  aside: ReactNode;
  onUp: (up: boolean) => void;
};

function ItemView({ it, rootKey, sid, live }: { it: Item; rootKey: string; sid: bigint; live: boolean }) {
  if (it.k === "day") return <DayRow label={it.label} />;
  if (it.k === "new") return <NewRow />;
  if (it.k === "you") return <YouRow m={it.m} at={it.at} rootKey={rootKey} sid={sid} />;
  if (it.k === "in") return <InRow x={it.x} at={it.at} />;
  if (it.k === "fold") return <Fold steps={it.steps} live={live} rootKey={rootKey} />;
  return <OutRow row={it.row} at={it.at} />;
}

type Anchor = { el: Element; top: number }[];

/** The scrolling log: sticks to the end while the reader is there, counts new blocks otherwise. */
export function Timeline({ list, rootKey, sid, st, ended, loading, earlier, loadingEarlier, onEarlier, error, last, phone, aside, onUp }: Props) {
  const tl = useRef<HTMLDivElement>(null);
  const pin = useRef(true);
  const seen = useRef({ n: 0, first: "", last: "" });
  const anchor = useRef<Anchor | null>(null);
  const [up, setUp] = useState(false);
  const [nn, setNn] = useState(0);
  const mark = (v: boolean) => {
    setUp(v);
    onUp(v);
  };
  const sync = () => {
    const el = tl.current;
    if (!el) return;
    const p = el.scrollHeight - el.scrollTop - el.clientHeight < 64;
    pin.current = p;
    mark(!p);
    if (p) setNn(0);
    // Reading upwards pulls in the earlier page before the top is reached.
    if (el.scrollTop < 400 && earlier && !loadingEarlier && !loading) early();
  };
  const bottom = () => {
    const el = tl.current;
    if (!el) return;
    pin.current = true;
    el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
    mark(false);
    setNn(0);
  };
  const early = () => {
    const el = tl.current;
    if (!el) return;
    const top = el.getBoundingClientRect().top;
    // The first rows in view; the earliest still mounted after the prepend is the one kept in place.
    anchor.current = [...el.querySelectorAll(".tl-in > .row")]
      .filter((c) => c.getBoundingClientRect().bottom > top)
      .slice(0, 4)
      .map((c) => ({ el: c, top: c.getBoundingClientRect().top }));
    onEarlier();
  };
  useLayoutEffect(() => {
    const el = tl.current;
    if (!el) return;
    const s = seen.current;
    const first = list[0]?.key ?? "";
    const lastKey = list[list.length - 1]?.key ?? "";
    if (!s.n) {
      if (list.length) el.scrollTop = el.scrollHeight;
      // Unread replies taller than the view open at their start, not at their end.
      const divider = el.querySelector(".row.k-new");
      if (divider) {
        const off = divider.getBoundingClientRect().top - el.getBoundingClientRect().top - 24;
        if (off < 0) el.scrollTop += off;
      }
    } else if (first !== s.first && anchor.current) {
      const a = anchor.current.find((x) => x.el.isConnected);
      if (a) el.scrollTop += a.el.getBoundingClientRect().top - a.top;
      anchor.current = null;
    } else if (lastKey !== s.last || list.length !== s.n) {
      const i = list.findIndex((x) => x.key === s.last);
      // The operator's own send always brings the log to its end.
      if (lastKey !== s.last && list[list.length - 1]?.k === "you") {
        pin.current = true;
        mark(false);
        setNn(0);
      }
      if (pin.current) el.scrollTop = el.scrollHeight;
      else if (lastKey !== s.last) setNn((x) => x + (i >= 0 ? list.length - 1 - i : 1));
    }
    if (!loadingEarlier) anchor.current = null;
    seen.current = { n: list.length, first, last: lastKey };
  });
  // A log shorter than the view cannot be scrolled up, so it fills itself.
  useEffect(() => {
    const el = tl.current;
    if (el && earlier && !loadingEarlier && !loading && el.scrollHeight <= el.clientHeight + 400) onEarlier();
  }, [list.length, earlier, loadingEarlier, loading]);
  const working = st.k === "working" && !ended;
  const tailFold = list.length && list[list.length - 1].k === "fold" ? list[list.length - 1].key : "";
  return (
    <div className="tlw">
      <div className="tl" ref={tl} onScroll={sync} tabIndex={0}>
        <div className="tl-in" style={{ "--tg": (phone ? 11 : 16) + "px" } as React.CSSProperties}>
          {loading && !list.length ? <p className="none">Loading the output log…</p> : null}
          {earlier ? (
            <button className="tl-early" type="button" disabled={loadingEarlier} onClick={early}>
              {loadingEarlier ? "Loading earlier…" : "Earlier"}
            </button>
          ) : null}
          {error ? <p className="none err">{error}</p> : null}
          {list.map((it) => (
            <ItemView key={it.key} it={it} rootKey={rootKey} sid={sid} live={working && it.key === tailFold} />
          ))}
          {!loading ? <Dock rootKey={rootKey} /> : null}
          {!loading ? <EndRow st={st} ended={ended} last={last} rootKey={rootKey} /> : null}
          <Gutter list={list} rootKey={rootKey} phone={phone} more={earlier} working={working} />
        </div>
      </div>
      {aside}
      {up ? (
        <button className="latest" onClick={bottom}>
          <span>Latest</span>
          {nn ? <b>{nn} new</b> : null}
        </button>
      ) : null}
    </div>
  );
}
