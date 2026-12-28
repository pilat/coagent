import { memo, useState, type ReactNode } from "react";
import { spawnedBy, subagentsOf } from "../Subagents";
import type { OutputRow } from "../gen/coagent/v1/coagent_pb";
import { S, hhmm, openCall, openHelper, sameList, useSlice } from "../lib/store";
import { Md } from "../Md";
import { parseStep, rowDate, type Tool } from "../run/items";
import { Rail, railStyle } from "./Rail";
import { dur, handedOut, nameOf, outOf } from "./rounds";

export function marks(tools: Tool[]): boolean[] {
  const count = Math.min(Math.max(tools.length, 1), 14);
  const all = Array<boolean>(count).fill(false);
  tools.forEach((t, i) => {
    if (t.err) all[Math.floor(i * count / tools.length)] = true;
  });
  return all;
}

export function ToolLine({ t }: { t: Tool }) {
  return (
    <div className={`fd-tl${t.err ? " err" : ""}`} title={t.arg ? `${t.name}: ${t.arg}` : t.name}>
      <b>{t.name}</b>
      {t.arg ? <span>{t.arg}</span> : null}
      {t.err ? <em>error</em> : null}
    </div>
  );
}

/** One step of a fold: the model's text before its calls, and the calls. `oid` ties it to a root output row. */
export type FoldStep = { key: string; owner: string; at: Date; text: string; tools: Tool[]; oid?: string; cls?: string };

function Steps({ steps }: { steps: FoldStep[] }) {
  const selected = useSlice(() => S.call ? `${S.helper || S.open}:${S.call}` : "");
  const open = (owner: string, id: string) => {
    const sub = spawnedBy(subagentsOf(S.open), owner, id);
    if (sub) openHelper(sub);
    else openCall(owner, id);
  };
  let last = "";
  return (
    <div className="fd-b">
      {steps.map((s) => {
        const t = hhmm(s.at);
        const at = t !== last ? t : "";
        last = t;
        return (
          <div className={`fd-s${s.cls ? " " + s.cls : ""}`} key={s.key} data-oid={s.oid}>
            {at ? <time>{at}</time> : null}
            {s.text ? (
              <div className="st-x">
                <Md text={s.text} />
              </div>
            ) : null}
            <div className="tools">
              {s.tools.map((x, i) => (
                <div key={i}>
                  <button className={`fd-o${selected === `${s.owner}:${x.id}` ? " on" : ""}`} type="button" onClick={() => open(s.owner, x.id)}>
                    <ToolLine t={x} />
                  </button>
                  {x.res ? <div className={`fd-res${x.err ? " err" : ""}`}>{x.res}</div> : null}
                </div>
              ))}
            </div>
          </div>
        );
      })}
    </div>
  );
}

/** Rounds handed out inside this fold, by name: two, then +N. */
function Chips({ rootKey, steps }: { rootKey: string; steps: OutputRow[] }) {
  const sig = useSlice(() => {
    const ids = new Set(steps.map((s) => s.id));
    return handedOut(subagentsOf(rootKey), ids)
      .map(({ x, r }) => {
        const out = outOf(r);
        const a = r.startedAt ? Number(r.startedAt.seconds) * 1000 : 0;
        const b = r.endedAt ? Number(r.endedAt.seconds) * 1000 : 0;
        const inside = ids.has(r.toOutputId) && a && b ? dur(b - a) : "";
        return [`${x.sessionId}:${r.seq}`, nameOf(x), x.rounds.length > 1 ? String(r.seq) : "", out, inside].join("\u0001");
      })
      .join("\u0002");
  });
  if (!sig) return null;
  const all = sig.split("\u0002").map((c) => c.split("\u0001"));
  return (
    <span className="fxs">
      {all.slice(0, 2).map(([key, name, seq, out, inside]) => (
        <button key={key} className={`fx s-${out}`} type="button" data-rnd={key}>
          <i className="lmp" />
          {name}
          {seq ? <i className="rb">r{seq}</i> : null}
          {inside ? <em>{inside}</em> : null}
        </button>
      ))}
      {all.length > 2 ? <span className="fx-n">+{all.length - 2}</span> : null}
    </span>
  );
}

/** A run of steps behind one line: counts, and the latest tool while the work runs. */
export function FoldView({ steps, live, chips, cls }: { steps: FoldStep[]; live: boolean; chips?: ReactNode; cls?: string }) {
  const [open, setOpen] = useState(false);
  const tools = steps.flatMap((s) => s.tools);
  const errs = tools.filter((t) => t.err).length;
  const lastTool = steps[steps.length - 1]?.tools.at(-1);
  const n = steps.length;
  return (
    <div className={`row k-fold${open ? " open" : ""}${live ? " live" : ""}${cls ? " " + cls : ""}`} style={railStyle}>
      <Rail />
      <div className="bd">
        <div className="fl">
          <button className="fold" type="button" aria-expanded={open} onClick={() => setOpen(!open)}>
            <span className="tk" aria-hidden="true">
              {marks(tools).map((failed, i) => (
                <i key={i} className={failed ? "err" : undefined} />
              ))}
            </span>
            <span className="fd-c">
              {live ? "Working through" : "Worked through"} {n} {n === 1 ? "step" : "steps"} · {tools.length} {tools.length === 1 ? "tool" : "tools"}
              {errs ? <em className="fd-e"> · {errs} {errs === 1 ? "error" : "errors"}</em> : null}
            </span>
            <span className="car">{open ? "▾" : "▸"}</span>
          </button>
          {open ? null : chips}
        </div>
        {live && !open && lastTool ? (
          <div className="fd-now lv-w hs-run">
            <span className="lv-t" key={steps[n - 1].key + lastTool.name + lastTool.arg}>
              <ToolLine t={lastTool} />
            </span>
          </div>
        ) : null}
        {open ? <Steps steps={steps} /> : null}
      </div>
    </div>
  );
}

const rowStep = (row: OutputRow): FoldStep => ({ ...parseStep(row), key: String(row.id), owner: String(row.sessionId), oid: String(row.id), at: rowDate(row) });

/** A run of the root's step rows. */
export const Fold = memo(
  function Fold({ steps, live, rootKey }: { steps: OutputRow[]; live: boolean; rootKey: string }) {
    return <FoldView steps={steps.map(rowStep)} live={live} chips={<Chips rootKey={rootKey} steps={steps} />} />;
  },
  (a, b) => a.live === b.live && a.rootKey === b.rootKey && sameList(a.steps, b.steps),
);
