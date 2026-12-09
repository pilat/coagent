import { useEffect } from "react";
import { FileField } from "./FileField";
import { FOLDER, N, TEMP, closeStart, projectNodes, startReady, startTask } from "./lib/navstate";
import { S, emit, toNav } from "./lib/store";
import { Pick } from "./ui";

/** The prototype's start view: type a task, pick where it lands, send. */
export function StartView({ phone }: { phone: boolean }) {
  const st = N.start;
  useEffect(() => document.getElementById("sv-msg")?.focus(), []);
  useEffect(() => {
    if (st?.proj === FOLDER) document.getElementById("sv-path")?.focus();
  }, [st?.proj]);
  if (!st) return null;
  const projects = projectNodes().filter((n) => !n.temp && !n.coordOnly);
  const opts = [{ v: TEMP, t: "a temporary project" }, { v: FOLDER, t: "another folder…" }, ...projects.map((n) => ({ v: n.dir, t: n.label }))];
  const models = [{ v: "", t: "default model" }, ...S.models.map((m) => ({ v: m.id, t: m.displayName || m.id }))];
  const note =
    st.proj === TEMP
      ? "The daemon creates a temporary project for it, listed under Temporary while a session in it lives."
      : st.proj === FOLDER
        ? "An existing folder on the daemon's host. It becomes a project and stays in the list."
        : `Starts in ${st.proj}.`;
  const set = (f: () => void) => {
    f();
    emit();
  };
  return (
    <main className="pane sv" aria-label="New task">
      <header className="pv-h">
        {phone ? (
          <button
            className="back"
            onClick={() => {
              closeStart();
              toNav();
            }}
            aria-label="Back to the tree"
          >
            ‹
          </button>
        ) : null}
        <div className="pv-k">{st.proj === TEMP ? "Lands in Temporary" : "New session"}</div>
        <h1>New task</h1>
      </header>
      <div className="sv-b">
        <div className="sv-slots">
          <span className="bld-g">
            <span className="w">In</span>
            <Pick v={st.proj} opts={opts} label="project" onPick={(v) => set(() => (st.proj = v))} />
          </span>
          {st.proj === FOLDER ? (
            <input
              id="sv-path"
              className="slot-in mono sv-path"
              aria-label="Folder path"
              value={st.path}
              placeholder="/absolute/path"
              autoCorrect="off"
              autoCapitalize="none"
              spellCheck={false}
              onChange={(e) => set(() => (st.path = e.target.value))}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  void startTask();
                }
              }}
            />
          ) : null}
          <span className="bld-g">
            <span className="w">Model</span>
            <Pick v={st.model} opts={models} label="model" onPick={(v) => set(() => (st.model = v))} />
          </span>
        </div>
        <form
          className="sv-box"
          onSubmit={(e) => {
            e.preventDefault();
            void startTask();
          }}
        >
          <FileField files={st.files} onChange={(files) => set(() => (st.files = files))} disabled={st.busy}>
            {(pick) => (
              <div className="cp-box">
                <textarea
                  id="sv-msg"
                  rows={3}
                  value={st.text}
                  placeholder="What needs doing?"
                  aria-label="What needs doing"
                  onChange={(e) => set(() => (st.text = e.target.value))}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && !e.shiftKey) {
                      e.preventDefault();
                      void startTask();
                    }
                  }}
                />
                {pick}
                <button className="send" type="submit" disabled={!startReady(st)}>
                  {st.busy ? "Starting…" : "Start"}
                </button>
              </div>
            )}
          </FileField>
        </form>
        {st.err ? <p className="cp-err">{st.err}</p> : <p className="sv-n">{note}</p>}
      </div>
    </main>
  );
}
