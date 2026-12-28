import { useSyncExternalStore } from "react";
import { useDetails } from "../lib/runs";
import { S } from "../lib/store";
import { HelperPane, subagentsOf } from "../Subagents";
import { CallPane } from "../thread/CallPane";
import { ProcessPane } from "../thread/Processes";
import { statusPlace } from "../thread/Status";
import { ThreadPane } from "../thread/ThreadPane";

const PHONE = 900;

function onResize(changed: () => void) {
  window.addEventListener("resize", changed);
  return () => window.removeEventListener("resize", changed);
}

const isSubagent = (id: string) => subagentsOf(S.open).some((x) => String(x.sessionId) === id);

function openPane(phone: boolean) {
  if (S.process) return <ProcessPane key={S.process} phone={phone} />;
  if (isSubagent(S.helper)) return <HelperPane phone={phone} />;
  if (S.call) return <CallPane key={`${S.helper}:${S.call}`} phone={phone} />;
  return null;
}

/** Holds the conversation of the client before this one, which reads what is open from the store. */
export function RunPage({ id }: { id: string }) {
  const width = useSyncExternalStore(onResize, () => window.innerWidth);
  const { details } = useDetails();
  const phone = width < PHONE;
  const pane = openPane(phone);
  const split = !!pane && !phone;
  const place = statusPlace(width, split, S.statusOpen);
  const layout = ["app", split && "split", place === "column" && "stat"].filter(Boolean).join(" ");
  // On a phone a subagent or a process takes the place of the conversation; a call of the run lies over it.
  const covered = phone && (!!S.process || isSubagent(S.helper));
  return (
    <div className={"page bridge d-afterglow" + (phone ? " ph" : "")}>
      <div className={layout}>
        {covered ? null : <ThreadPane phone={phone} place={place} stored={details?.find((d) => String(d.id) === id)} />}
        {pane}
      </div>
    </div>
  );
}
