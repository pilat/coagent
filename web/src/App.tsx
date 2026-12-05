import { useEffect, useRef, useState } from "react";
import { Gate } from "./Gate";
import { MOCK } from "./lib/client";
import { N, closeSearch, openSearch, projectNodes } from "./lib/navstate";
import { S, emit, startLive, useStore } from "./lib/store";
import { useAuth } from "./lib/token";
import { Nav, RailNav } from "./Nav";
import { ProjectView } from "./ProjectView";
import { SearchPanel } from "./Search";
import { StartView } from "./Start";
import { HelperPane, subagentsOf } from "./Subagents";
import { ThreadPane } from "./Thread";

export function App() {
  const { token, notice } = useAuth();
  if (!token && !MOCK) {
    return (
      <div className="page">
        <div className="proof-scroll">
          <Gate notice={notice} />
        </div>
      </div>
    );
  }
  return <Shell />;
}

function useWidth() {
  const [w, setW] = useState(window.innerWidth);
  useEffect(() => {
    const f = () => setW(window.innerWidth);
    window.addEventListener("resize", f);
    return () => window.removeEventListener("resize", f);
  }, []);
  return w;
}

function Shell() {
  useStore();
  useEffect(startLive, []);
  const w = useWidth();
  const landed = useRef(false);
  useEffect(() => {
    if (!S.loaded || landed.current) return;
    landed.current = true;
    // With no route in the URL, land on the project used most recently.
    const first = window.location.hash ? undefined : projectNodes().find((n) => !n.coordOnly);
    if (first && first.name !== S.proj) {
      S.proj = first.name;
      emit();
    }
  });
  const [treeOpen, setTreeOpen] = useState(false);
  useEffect(() => {
    const key = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === "k") {
        e.preventDefault();
        openSearch();
        return;
      }
      if (e.key !== "Escape") return;
      if (N.search) closeSearch();
      else if (treeOpen) setTreeOpen(false);
    };
    window.addEventListener("keydown", key);
    return () => window.removeEventListener("keydown", key);
  }, [treeOpen]);
  const phone = w < 900;
  const mid = !phone && w < 1200;
  const thread = S.view === "thread" && !!S.open && !N.start;
  const helper = thread && !!S.helper && subagentsOf(S.open).some((x) => String(x.sessionId) === S.helper);
  const split = helper && !phone;
  const rail = mid && split;
  const v = S.phone === "helper" && !helper ? "main" : S.phone;
  const main = N.start ? <StartView phone={phone} /> : thread ? <ThreadPane key={S.open} phone={phone} /> : <ProjectView key={S.proj} phone={phone} />;
  return (
    <div className={"page d-afterglow" + (phone ? " ph" : "")}>
      <div className={"app" + (split ? " split" : "") + (mid ? " mid" : "")}>
        {phone ? (v === "nav" ? <Nav phone /> : null) : rail ? <RailNav onOpen={() => setTreeOpen(true)} /> : <Nav phone={false} />}
        {!phone || v === "main" ? main : null}
        {helper && (!phone || v === "helper") ? <HelperPane phone={phone} /> : null}
        {rail && treeOpen ? (
          <div className="tree-ov" onClick={() => setTreeOpen(false)}>
            <Nav phone={false} />
          </div>
        ) : null}
        {N.search ? <SearchPanel phone={phone} /> : null}
      </div>
    </div>
  );
}
