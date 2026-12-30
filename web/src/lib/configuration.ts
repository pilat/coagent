import type { MessageInitShape } from "@bufbuild/protobuf";
import { useEffect, useRef, useState } from "react";
import type { ChangeConfigurationRequestSchema, GetConfigurationResponse, ProviderSchema } from "../gen/coagent/v1/coagent_pb";
import { configuration, handleApiError, isRefusal, isStale } from "./client";
import { named } from "./differences";
import { loadModels } from "./live";
import { emit } from "./store";
import { getToken } from "./token";
import { useReread } from "./useReread";

export type Change = MessageInitShape<typeof ChangeConfigurationRequestSchema>["change"];

type Restart = { state: "no" | "running" | "done"; since: number; changes: string[]; revision?: string };

const NO_RESTART: Restart = { state: "no", since: 0, changes: [] };
const KEY = "coagent.restart";
let mountedRead: AbortSignal | undefined;
const reads = { issued: 0, answered: 0 };

/** A page that is loaded again during a restart still knows about it. */
function keptRestart(): Restart {
  try {
    return (JSON.parse(sessionStorage.getItem(KEY) ?? "null") as Restart | null) ?? NO_RESTART;
  } catch {
    return NO_RESTART;
  }
}

/** What config.yaml says beside what the server uses, and the restart this tab asked for. */
export const C = {
  value: null as GetConfigurationResponse | null,
  error: "",
  readRequest: 0,
  restart: keptRestart(),
  rollbackClosed: false,
};

export const restarting = () => C.restart.state === "running";

/** The server drains for up to 45 seconds and then starts; after two minutes something is wrong. */
export const restartOverdue = () => restarting() && Date.now() - C.restart.since > 120_000;

function setRestart(restart: Restart) {
  C.restart = restart;
  try {
    sessionStorage.setItem(KEY, JSON.stringify(restart));
  } catch {
    // The restart is then only known until the page is loaded again.
  }
}

export async function readConfiguration(signal = mountedRead) {
  const token = getToken();
  const restart = C.restart;
  if (!token || signal?.aborted) return;
  const requested = ++reads.issued;
  const answer = await configuration.getConfiguration({}, { signal });
  if (signal?.aborted || getToken() !== token || restart !== C.restart || requested < reads.answered) return;
  reads.answered = requested;
  const modelsChanged = C.value !== null &&
    JSON.stringify([C.value.inUse?.providers, C.value.inUse?.models, C.value.inUse?.defaultModel]) !==
    JSON.stringify([answer.inUse?.providers, answer.inUse?.models, answer.inUse?.defaultModel]);
  C.value = answer;
  C.error = "";
  if (!answer.rolledBack) C.rollbackClosed = false;
  if (C.restart.state === "done" && (answer.restartPending || answer.problem || answer.revision !== C.restart.revision)) setRestart(NO_RESTART);
  // A file that is not valid says nothing: until it is corrected the pages show what the server uses.
  C.value.saved ??= C.value.inUse;
  // Until it goes away the old server still answers, and says that the restart is pending.
  // One that still answers so after two minutes is running, and something else has changed the file meanwhile.
  const restarted = restarting() && (answer.rolledBack || !answer.restartPending || restartOverdue());
  if (restarted) {
    const taken = answer.revision === C.restart.revision && !answer.restartPending && !answer.rolledBack;
    setRestart(taken ? { ...C.restart, state: "done" } : NO_RESTART);
    C.rollbackClosed = false;
  }
  if (signal && (modelsChanged || restarted)) void loadModels(signal);
  emit();
}

/** Retries a failed read without losing the last answer. */
export function retryConfiguration() {
  if (!getToken()) return;
  C.readRequest++;
  emit();
}

/** Keeps the configuration fresh for every page: a hand edit or a model's edit has no event. */
export function useConfigurationReads() {
  const error = useReread(async (signal) => {
    mountedRead = signal;
    if (!getToken()) return false;
    await readConfiguration(signal);
    return !!getToken();
  }, [C.readRequest]);
  C.error = restarting() ? "" : error;
  useEffect(() => () => {
    mountedRead = undefined;
    C.value = null;
    C.error = "";
  }, []);
}

/** Why the server refused; `stale` when the file had changed since the revision that was sent. */
export type Refusal = { text: string; stale: boolean; general?: boolean };

const STALE = "The configuration was changed by somebody else meanwhile. Check the values and try again.";

/** The form or the row says what a refusal is about, so its place in config.yaml is left out. */
export function refusalText(text: string): string {
  const reason = text.replace(/^[a-z_]+(\.\w+)+: /, "");
  return reason.charAt(0).toUpperCase() + reason.slice(1);
}

async function refused(act: Promise<unknown>): Promise<Refusal | null> {
  try {
    await act;
    return null;
  } catch (err) {
    const text = handleApiError(err);
    const refusal: Refusal = isStale(err) ? { text: STALE, stale: true } : { text: refusalText(text), stale: false };
    if (!refusal.stale && !isRefusal(err)) refusal.general = true;
    return refusal;
  }
}

async function changed(act: Promise<unknown>): Promise<Refusal | null> {
  const refusal = await refused(act);
  if (!refusal) setRestart(NO_RESTART);
  try {
    await readConfiguration();
  } catch (error) {
    return refusal ?? { text: `Changed, but cannot read the configuration: ${handleApiError(error)}`, stale: false, general: true };
  }
  return refusal;
}

/** Writes one change for the file of this revision. */
export const changeConfiguration = (change: Change, revision = C.value?.revision) =>
  changed(configuration.changeConfiguration({ revision, change }));

/** Returns the file to what the server uses now. */
export const discardChanges = (revision = C.value?.revision) =>
  changed(configuration.discardConfiguration({ revision }));

/** Pins a form to its opened revision; only an Aborted refusal advances it. */
export function useConfigurationAct(act: (revision?: string) => Promise<Refusal | null>, onDone: () => void) {
  const [revision, setRevision] = useState(C.value?.revision);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<Refusal | null>(null);
  const running = useRef(false);
  const run = async () => {
    if (running.current || restarting()) return;
    running.current = true;
    setBusy(true);
    const answer = await act(revision);
    running.current = false;
    setBusy(false);
    setRefusal(answer);
    if (answer?.stale) setRevision(C.value?.revision);
    if (!answer) onDone();
  };
  return { busy, refusal, run, clear: () => setRefusal(null) };
}

/** A change made by one click in a list; its refusal belongs to the row it was made in. */
export function useRowChange() {
  const [busy, setBusy] = useState("");
  const running = useRef(false);
  const [refused, setRefused] = useState({ key: "", text: "" });
  const clear = () => setRefused({ key: "", text: "" });
  const change = async (key: string, made: Change) => {
    if (restarting() || running.current) return;
    running.current = true;
    setBusy(key);
    clear();
    const refusal = await changeConfiguration(made);
    running.current = false;
    setBusy("");
    if (refusal) setRefused({ key, text: refusal.text });
  };
  return { refused, change, clear, busy };
}

export async function restartServer(revision = C.value?.revision): Promise<Refusal | null> {
  const changes = (C.value?.pending ?? []).map(named);
  const refusal = await refused(configuration.applyConfiguration({ revision }));
  if (refusal) {
    await readConfiguration().catch(() => {});
    return refusal;
  }
  setRestart({ state: "running", since: Date.now(), changes, revision });
  emit();
  return null;
}

export function closeRestartNote() {
  setRestart(NO_RESTART);
  emit();
}

/** Checks a provider without saving it or sending a completion. */
export async function providerModels(provider: MessageInitShape<typeof ProviderSchema>): Promise<string[]> {
  return (await configuration.listProviderModels({ provider })).modelIds;
}

export function closeRollbackNote() {
  C.rollbackClosed = true;
  emit();
}
