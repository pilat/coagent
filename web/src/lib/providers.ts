import type { Provider } from "../gen/coagent/v1/coagent_pb";
import { C } from "./configuration";
import { Kind as Differs, waitsFor, type Change } from "./differences";

type Kind = { value: string; label: string; name: string; key: boolean; url: boolean; start: string };

/** The drivers of a provider with the fields each one takes; `start` fills the address of a new one. */
export const KINDS: Kind[] = [
  { value: "anthropic", label: "Anthropic", name: "anthropic", key: true, url: false, start: "" },
  { value: "openai", label: "OpenAI or compatible", name: "openai", key: true, url: true, start: "https://api.openai.com/v1" },
  { value: "openrouter", label: "OpenRouter", name: "openrouter", key: true, url: true, start: "https://openrouter.ai/api/v1" },
  { value: "google-sa", label: "Google Vertex AI", name: "vertex", key: false, url: true, start: "" },
];

export const kindOf = (driver: string) => KINDS.find((kind) => kind.value === driver);

export const savedProviders = () => C.value?.saved?.providers ?? [];

export type ProviderRow = { provider: Provider; change?: Change };

/** The saved providers and the removed ones that runs can use until the restart, by name. */
export function providerRows(): ProviderRow[] {
  const saved = savedProviders();
  const names = new Set(saved.map((provider) => provider.name));
  const removed = (C.value?.inUse?.providers ?? []).filter((provider) => !names.has(provider.name));
  const pending = C.value?.pending ?? [];
  return [...saved, ...removed]
    .map((provider) => ({ provider, change: waitsFor(pending, Differs.PROVIDER, provider.name) }))
    .sort((a, b) => a.provider.name.localeCompare(b.provider.name));
}

/** Why a name of the secrets file cannot serve the boxes: it is a provider's own key. */
export function providerOfKey(secret: string): string {
  const provider = savedProviders().find((entry) => entry.keySecret === secret);
  return provider ? `used by provider ${provider.name}` : "";
}

export const boxSecretReason = (secret: string) =>
  C.value?.saved?.boxSecrets.some((entry) => entry.name === secret) ? "used in the boxes" : "";

/** A free name for a new provider of this kind. */
export function freeName(kind: string): string {
  const names = new Set(savedProviders().map((provider) => provider.name));
  const base = kindOf(kind)?.name ?? "";
  let name = base;
  for (let n = 2; names.has(name); n++) name = `${base}-${n}`;
  return name;
}

/** The one unused provider-eligible name matching this kind; empty when there is none or a choice. */
export function likelyKey(kind: string): string {
  const wanted = kindOf(kind)?.name.toUpperCase();
  const free = (C.value?.providerKeyNames ?? []).filter(
    (name) => wanted && name.toUpperCase().includes(wanted) && !providerOfKey(name),
  );
  return free.length === 1 ? free[0] : "";
}

/** The key's value is never part of a form. */
export type Draft = { name: string; driver: string; keySecret: string; baseUrl: string; saFile: string; catalog: string };

export const draftOf = (provider?: Provider): Draft => ({
  name: provider?.name ?? "",
  driver: provider?.driver ?? "",
  keySecret: provider?.keySecret ?? "",
  baseUrl: provider?.baseUrl ?? "",
  saFile: provider?.saFile ?? "",
  catalog: provider?.catalog ?? "",
});

/** Omitting an inline key keeps it byte for byte until another name is selected. */
export function changeOf(draft: Draft, keyInFile: boolean, name = draft.name.trim()) {
  const kind = kindOf(draft.driver);
  return {
    name,
    driver: draft.driver,
    keySecret: kind?.key ? (!draft.keySecret && keyInFile ? undefined : draft.keySecret) : undefined,
    baseUrl: kind?.url ? draft.baseUrl.trim() : undefined,
    saFile: kind?.key ? undefined : draft.saFile.trim(),
    catalog: draft.driver === "openrouter" ? undefined : draft.catalog.trim(),
  };
}

/** An inline key counts as present because the server keeps it. */
export function complete(draft: Draft, keyInFile: boolean): boolean {
  const kind = kindOf(draft.driver);
  if (!kind) return false;
  return (
    (kind.key ? !!draft.keySecret || keyInFile : !!draft.saFile.trim()) &&
    (!kind.url || !!draft.baseUrl.trim())
  );
}
