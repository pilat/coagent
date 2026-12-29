import { useSyncExternalStore } from "react";
import { adoptTokenFragment } from "./token";

/** What is open beside a run's conversation; a call names the session that made it. */
export type RunPane =
  | { kind: "subagent"; id: string }
  | { kind: "process"; id: string }
  | { kind: "call"; owner: string; id: string };

export type ProjectTab = "runs" | "pipeline" | "environment";

/** Every page of the client. The address keeps it in the hash, so a reload, a link and Back all land on it. */
export type Route =
  | { page: "projects" }
  | { page: "project"; workDir: string; tab: ProjectTab }
  | { page: "runs" }
  | { page: "run"; id: string; pane: RunPane | null }
  | { page: "pipelines" }
  | { page: "environments" }
  | { page: "secrets" };

const RUNS: Route = { page: "runs" };

function decoded(part = ""): string {
  try {
    return decodeURIComponent(part);
  } catch {
    return "";
  }
}

function parsePane([kind, first, second]: string[]): RunPane | null {
  const id = decoded(first);
  if ((kind === "subagent" || kind === "process") && id) return { kind, id };
  if (kind === "call" && /^\d+$/.test(id) && decoded(second)) return { kind, owner: id, id: decoded(second) };
  return null;
}

const parseTab = (part = ""): ProjectTab => (part === "pipeline" || part === "environment" ? part : "runs");

/** An address that names no page is the list of runs. */
export function parseRoute(hash: string): Route {
  const [section, id, ...rest] = hash.replace(/^#\//, "").split("/");
  if (section === "runs" && /^\d+$/.test(id ?? "")) return { page: "run", id, pane: parsePane(rest) };
  if (section === "projects") {
    if (!id) return { page: "projects" };
    const workDir = decoded(id);
    if (workDir) return { page: "project", workDir, tab: parseTab(rest[0]) };
  }
  if ((section === "pipelines" || section === "environments" || section === "secrets") && !id && !rest.length) {
    return { page: section };
  }
  return RUNS;
}

export function hrefOf(route: Route): string {
  if (route.page === "project") {
    const address = `#/projects/${encodeURIComponent(route.workDir)}`;
    return route.tab === "runs" ? address : `${address}/${route.tab}`;
  }
  if (route.page !== "run") return `#/${route.page}`;
  const { id, pane } = route;
  if (!pane) return `#/runs/${id}`;
  if (pane.kind === "call") return `#/runs/${id}/call/${pane.owner}/${encodeURIComponent(pane.id)}`;
  return `#/runs/${id}/${pane.kind}/${encodeURIComponent(pane.id)}`;
}

let current = parseRoute(window.location.hash);
const listeners = new Set<() => void>();

window.addEventListener("hashchange", () => {
  const adopted = adoptTokenFragment();
  const { hash } = window.location;
  // Keep history entries reloadable after following a message anchor.
  if (!adopted && hash && !hash.startsWith("#/")) {
    history.replaceState(null, "", hrefOf(current));
    return;
  }
  current = adopted ? RUNS : parseRoute(hash);
  listeners.forEach((f) => f());
});

export const currentRoute = () => current;

export function onRoute(changed: () => void) {
  listeners.add(changed);
  return () => {
    listeners.delete(changed);
  };
}

export const useRoute = () => useSyncExternalStore(onRoute, currentRoute, currentRoute);

export function go(route: Route) {
  window.location.hash = hrefOf(route);
}
