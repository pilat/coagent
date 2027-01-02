import { useSyncExternalStore } from "react";
import { adoptTokenFragment } from "./token";

/** What is chosen in a run's tree, or a tool call to open in the conversation of the session that made it. */
export type RunPane =
  | { kind: "subagent"; id: string }
  | { kind: "process"; id: string }
  | { kind: "call"; owner: string; id: string };

export type BlockPane = { kind: "block"; name: string; attempt: string };
export type ProjectTab = "runs" | "sessions" | "pipelines" | "environment" | "chat";

/** Every page of the client. The address keeps it in the hash, so a reload, a link and Back all land on it. */
export type Route =
  | { page: "projects" }
  | { page: "project"; workDir: string; tab: ProjectTab; pane?: RunPane | null; chatSession?: string }
  | { page: "pipelines" }
  | { page: "pipeline"; workDir: string; id: string }
  | { page: "runs" }
  | { page: "run"; id: string; pane: RunPane | BlockPane | null }
  | { page: "sessions" }
  | { page: "session"; id: string; pane: RunPane | null }
  | { page: "environments" }
  | { page: "secrets" }
  | { page: "ssh" }
  | { page: "providers" }
  | { page: "models"; provider?: string };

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

const parseTab = (part = ""): ProjectTab => {
  return part === "sessions" || part === "runs" || part === "environment" ? part : "pipelines";
};

function parseBlock([kind, name, attempt = ""]: string[]): BlockPane | null {
  const block = decoded(name);
  return kind === "block" && block && /^\d*$/.test(attempt) ? { kind, name: block, attempt } : null;
}

/** An address that names no page is the list of runs. */
export function parseRoute(hash: string): Route {
  const [section, id, ...rest] = hash.replace(/^#\//, "").split("/");
  if (/^\d+$/.test(id ?? "")) {
    if (section === "runs") return { page: "run", id, pane: parseBlock(rest) ?? parsePane(rest) };
    if (section === "sessions") return { page: "session", id, pane: parsePane(rest) };
  }
  if (section === "projects") {
    if (!id) return { page: "projects" };
    const workDir = decoded(id);
    const [tab, pipeline = ""] = rest;
    if (workDir && tab === "pipelines" && /^(\d+|new|example)$/.test(pipeline)) {
      return { page: "pipeline", workDir, id: pipeline };
    }
    if (workDir && tab === "chat") {
      const chatSession = /^\d+$/.test(pipeline) ? pipeline : undefined;
      return { page: "project", workDir, tab, chatSession, pane: parsePane(rest.slice(chatSession ? 2 : 1)) };
    }
    if (workDir) return { page: "project", workDir, tab: parseTab(tab) };
  }
  if (section === "models" && !rest.length) return id ? { page: "models", provider: decoded(id) } : { page: "models" };
  if (
    (section === "sessions" || section === "pipelines" || section === "environments" ||
      section === "secrets" || section === "ssh" || section === "providers") &&
    !id &&
    !rest.length
  ) {
    return { page: section };
  }
  return RUNS;
}

export function hrefOf(route: Route): string {
  if (route.page === "models" && route.provider) return `#/models/${encodeURIComponent(route.provider)}`;
  if (route.page === "pipeline") {
    return `#/projects/${encodeURIComponent(route.workDir)}/pipelines/${route.id}`;
  }
  if (route.page === "project") {
    const root = route.pane && route.chatSession ? `/${route.chatSession}` : "";
    return paneHref(`#/projects/${encodeURIComponent(route.workDir)}/${route.tab}${root}`, route.pane);
  }
  if (route.page !== "run" && route.page !== "session") return `#/${route.page}`;
  const { page, id, pane } = route;
  return paneHref(`#/${page}s/${id}`, pane);
}

function paneHref(address: string, pane?: RunPane | BlockPane | null): string {
  if (!pane) return address;
  if (pane.kind === "call") return `${address}/call/${pane.owner}/${encodeURIComponent(pane.id)}`;
  if (pane.kind === "block") {
    return `${address}/block/${encodeURIComponent(pane.name)}${pane.attempt ? `/${pane.attempt}` : ""}`;
  }
  return `${address}/${pane.kind}/${encodeURIComponent(pane.id)}`;
}

const isList = ({ page }: Route) => ["runs", "sessions", "projects", "project", "pipelines", "pipeline"].includes(page);
const isItem = ({ page }: Route) => page === "run" || page === "session";

let current = parseRoute(window.location.hash);
let listed: Route | null = null;
let pipelineList: Route | null = null;
let held: ((next: Route, proceed: () => void) => void) | null = null;
const listeners = new Set<() => void>();

window.addEventListener("hashchange", () => {
  const adopted = adoptTokenFragment();
  const { hash } = window.location;
  // Keep history entries reloadable after following a message anchor.
  if (!adopted && hash && !hash.startsWith("#/")) {
    history.replaceState(null, "", hrefOf(current));
    return;
  }
  const next = adopted ? RUNS : parseRoute(hash);
  if (held && !adopted && hrefOf(next) !== hrefOf(current)) {
    // place.ts gives a state to every entry that was shown, so one without it is new.
    if (history.state) {
      history.pushState({}, "", hrefOf(current));
      held(next, () => history.back());
    } else {
      history.replaceState({}, "", hrefOf(current));
      held(next, () => go(next));
    }
    return;
  }
  if (isItem(next) && !isItem(current)) listed = isList(current) ? current : null;
  if (next.page === "pipeline" && current.page !== "pipeline" && !isItem(current)) {
    pipelineList = current.page === "pipelines" || current.page === "project" ? current : null;
  }
  current = next;
  listeners.forEach((f) => f());
});

export const currentRoute = () => current;

/** The list from which the addressed run was opened; the runs when it was opened by its address. */
export const lastList = (fallback: Route) => listed ?? fallback;

/** A pipeline returns to the list it was opened from, including its kept search and order. */
export const cameFrom = (other: Route): Route => pipelineList ?? other;

export function onRoute(changed: () => void) {
  listeners.add(changed);
  return () => {
    listeners.delete(changed);
  };
}

export const useRoute = () => useSyncExternalStore(onRoute, currentRoute, currentRoute);

export function holdRoute(onAway: (next: Route, proceed: () => void) => void): () => void {
  held = onAway;
  return () => {
    if (held === onAway) held = null;
  };
}

export function go(route: Route) {
  if (held && hrefOf(route) !== hrefOf(current)) {
    held(route, () => go(route));
    return;
  }
  window.location.hash = hrefOf(route);
}

/** Puts a page in the place of the present one, to which Back then does not return. */
export function replaceRoute(route: Route) {
  window.location.replace(hrefOf(route));
}
