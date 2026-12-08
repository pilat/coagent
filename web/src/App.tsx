import { useEffect, useState } from "react";
import { Gate } from "./Gate";
import { Home } from "./Home";
import { N, closeSearch, openSearch } from "./lib/navstate";
import { recoverInterruptedUploads } from "./lib/send";
import { S, startLive, useStore } from "./lib/store";
import { useAuth } from "./lib/token";
import { Nav, RailNav } from "./Nav";
import { ProjectView } from "./ProjectView";
import { SearchPanel } from "./Search";
import { StartView } from "./Start";
import { HelperPane, subagentsOf } from "./Subagents";
import { ThreadPane } from "./Thread";
import { CallPane } from "./thread/CallPane";
import { ProcessPane } from "./thread/Processes";
import { statusPlace } from "./thread/Status";

export function App() {
  const { token, notice } = useAuth();
  if (!token) {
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
  useEffect(() => {
    recoverInterruptedUploads();
    return startLive();
  }, []);
  const w = useWidth();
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
  const process = thread && !!S.process;
  const call = thread && !!S.call;
  const split = (helper || process || call) && !phone;
  const place = statusPlace(w, split, S.statusOpen);
  const rail = mid && split;
  const v = S.phone === "helper" && !helper && !process ? "main" : S.phone;
  const main = N.start ? (
    <StartView phone={phone} />
  ) : thread ? (
    <ThreadPane key={S.open} phone={phone} place={place} />
  ) : S.view === "home" ? (
    <Home phone={phone} />
  ) : (
    <ProjectView key={S.proj} phone={phone} />
  );
  return (
    <div className={"page d-afterglow" + (phone ? " ph" : "")}>
      <div className={"app" + (split ? " split" : "") + (mid ? " mid" : "") + (thread && place === "column" ? " stat" : "")}>
        {phone ? (v === "nav" ? <Nav phone /> : null) : rail ? <RailNav onOpen={() => setTreeOpen(true)} /> : <Nav phone={false} />}
        {!phone || v === "main" ? main : null}
        {!phone || v === "helper" || call ? (
          process ? <ProcessPane key={S.process} phone={phone} /> : helper ? <HelperPane phone={phone} /> : call ? <CallPane key={`${S.helper}:${S.call}`} phone={phone} /> : null
        ) : null}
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
