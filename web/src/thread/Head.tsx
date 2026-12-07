import { useState } from "react";
import { handleApiError, sessions } from "../lib/client";
import { S, displayTitle, emit, openHome, openProject, refreshList, toNav, type Root, type RootState } from "../lib/store";
import { Menu, Pick } from "../ui";
import { StatusChip, useBranch, type StatusPlace } from "./Status";

export type Ask = "kill" | "coord" | "uncoord" | null;

function modelLabel(r: Root): string {
  return r.model ? r.model + (r.effort ? ", " + r.effort : "") : "default model";
}

export function Head({ r, st, phone, place, compact, onAsk }: { r: Root; st: RootState; phone: boolean; place: StatusPlace; compact: boolean; onAsk: (a: Ask) => void }) {
  const [edit, setEdit] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const branch = useBranch(r);
  const opts = S.models.map((m) => ({ v: m.id, t: m.displayName || m.name || m.id }));
  const cur = S.models.find((m) => m.id === r.model);
  const levels = cur?.effortLevels ?? [];
  // A new model keeps the current effort when it accepts it, otherwise lands on its own default.
  const pickModel = (id: string) => {
    const m = S.models.find((x) => x.id === id);
    const effort = m && m.effortLevels.includes(r.effort) ? r.effort : (m?.defaultEffort ?? "");
    void setModel(id, effort);
  };
  const setModel = async (model: string, effort: string) => {
    try {
      await sessions.setSessionModel({ sessionId: r.id, model, effort });
      r.model = model;
      r.effort = effort;
      setErr(null);
      emit();
      refreshList(0);
    } catch (e) {
      setErr(handleApiError(e));
    }
  };
  const rename = async () => {
    const t = (edit ?? "").trim();
    if (!t) return setEdit(null);
    try {
      await sessions.setSessionTitle({ sessionId: r.id, title: t });
      r.title = t;
      setEdit(null);
      setErr(null);
      emit();
      refreshList(0);
    } catch (e) {
      setErr(handleApiError(e));
    }
  };
  const stop = async () => {
    try {
      await sessions.stopSession({ sessionId: r.id });
      refreshList(300);
    } catch (e) {
      setErr(handleApiError(e));
    }
  };
  const items: [string, () => void][] = [
    ["Rename", () => setEdit(r.title)],
    r.orch ? ["Stop coordinating", () => onAsk("uncoord")] : ["Make coordinator…", () => onAsk("coord")],
    ["Kill session…", () => onAsk("kill")],
  ];
  return (
    <header className={`hd${compact ? " compact" : ""}${r.orch ? " is-coord" : ""}`}>
      {phone ? (
        <button
          className="back"
          onClick={() => (S.back === "home" ? openHome() : r.orch ? toNav() : openProject(r.projectDir))}
          aria-label={S.back === "home" ? "Back to Home" : r.orch ? "Back to the tree" : `Back to ${r.project}`}
        >
          ‹
        </button>
      ) : null}
      <div className="hd-a">
        <button className="proj" onClick={() => openProject(r.projectDir)}>
          {r.project}
        </button>
        {branch ? (
          <span className="hd-br" title={"Git branch: " + branch}>
            {branch}
          </span>
        ) : null}
        {r.orch ? <span className="by">coordinator</span> : null}
        {opts.length ? (
          <span className="hd-model">
            <Pick v={r.model} opts={opts} label={modelLabel(r)} onPick={pickModel} />
            {levels.length ? (
              <span className="eff" role="radiogroup" aria-label="Effort">
                {levels.map((e) => (
                  <button
                    key={e}
                    type="button"
                    role="radio"
                    aria-checked={e === r.effort}
                    className={e === r.effort ? "on" : ""}
                    onClick={() => e !== r.effort && void setModel(r.model, e)}
                  >
                    {e}
                  </button>
                ))}
              </span>
            ) : null}
          </span>
        ) : (
          <span className="model">{modelLabel(r)}</span>
        )}
      </div>
      {edit != null ? (
        <form
          className="hd-ren"
          onSubmit={(e) => {
            e.preventDefault();
            void rename();
          }}
        >
          <input
            autoFocus
            maxLength={80}
            value={edit}
            aria-label="Session title"
            onChange={(e) => setEdit(e.target.value)}
            onKeyDown={(e) => e.key === "Escape" && setEdit(null)}
          />
          <button className="btn" type="submit">
            Save
          </button>
          <button className="lnk" type="button" onClick={() => setEdit(null)}>
            Cancel
          </button>
        </form>
      ) : (
        <h1>{displayTitle(r)}</h1>
      )}
      <div className="hd-s">
        <i className="lamp" />
        <b className="stw">{st.word}</b>
        {err ? <span className="hd-err">{err}</span> : r.scheduled ? <span className="sen">has a schedule</span> : null}
        {place !== "column" ? <StatusChip key={place} r={r} phone={phone} place={place} /> : null}
      </div>
      <div className="hd-b">
        {st.k === "working" ? (
          <button className="stop" onClick={() => void stop()} title="Stop">
            Stop
          </button>
        ) : null}
        <Menu label="Session actions" cls="mn-r" items={items} />
      </div>
    </header>
  );
}

export function AskBar({ ask, r, close }: { ask: Ask; r: Root; close: () => void }) {
  const [err, setErr] = useState<string | null>(null);
  if (!ask) return null;
  const run = async () => {
    try {
      if (ask === "kill") {
        await sessions.killSession({ sessionId: r.id });
      } else {
        await sessions.setOrchestratorMode({ sessionId: r.id, on: ask === "coord" });
        r.orch = ask === "coord";
        emit();
      }
      refreshList(0);
      close();
    } catch (e) {
      setErr(handleApiError(e));
    }
  };
  const text =
    ask === "kill"
      ? "Kill this session? It ends for good; its output stays readable."
      : ask === "coord"
        ? "Its agent will be able to read, message and start sessions in other projects."
        : "It goes back to an ordinary session in its project.";
  const verb = ask === "kill" ? "Kill session" : ask === "coord" ? "Make coordinator" : "Stop coordinating";
  return (
    <div className={`ask${ask === "kill" ? " ask-kill" : ""}`} role="group" aria-label={verb}>
      <span>{err ?? text}</span>
      <span className="ask-b">
        <button className="btn" type="button" onClick={() => void run()}>
          {verb}
        </button>
        <button className="lnk" type="button" onClick={close}>
          Not now
        </button>
      </span>
    </div>
  );
}

