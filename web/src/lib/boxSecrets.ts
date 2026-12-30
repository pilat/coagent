import type { Secret } from "../gen/coagent/v1/coagent_pb";
import { C } from "./configuration";
import { Change, Kind, waitsFor } from "./differences";

export type SecretHost = { host: string; change?: "added" | "removed" };

/** A secret of the boxes as it will be after a restart, with what is different until then. */
export type SecretRow = { name: string; hosts: SecretHost[]; change?: Change };

function hostsOf(saved: string[], used: string[]): SecretHost[] {
  const kept = saved.map((host): SecretHost => (used.includes(host) ? { host } : { host, change: "added" }));
  const dropped = used.filter((host) => !saved.includes(host)).map((host): SecretHost => ({ host, change: "removed" }));
  return [...kept, ...dropped];
}

/** The saved secrets and the removed ones that boxes can use until the restart, by name. */
export function secretRows(): SecretRow[] {
  const saved = C.value?.saved?.boxSecrets ?? [];
  const used = new Map((C.value?.inUse?.boxSecrets ?? []).map((secret) => [secret.name, secret]));
  const pending = C.value?.pending ?? [];
  const names = new Set(saved.map((secret) => secret.name));
  const row = ({ name, hosts }: Secret): SecretRow => {
    const change = waitsFor(pending, Kind.BOX_SECRET, name);
    const shown = change === Change.CHANGED
      ? hostsOf(hosts, used.get(name)?.hosts ?? [])
      : hosts.map((host) => ({ host }));
    return { name, change, hosts: shown };
  };
  const removed = [...used.values()].filter((secret) => !names.has(secret.name));
  return [...saved, ...removed].map(row).sort((a, b) => a.name.localeCompare(b.name));
}

export const savedHosts = (name: string) => C.value?.saved?.boxSecrets.find((secret) => secret.name === name)?.hosts ?? [];

export const usedHosts = (name: string) => C.value?.inUse?.boxSecrets.find((secret) => secret.name === name)?.hosts ?? [];
