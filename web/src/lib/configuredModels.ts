import { create } from "@bufbuild/protobuf";
import { ModelSchema, type ConfiguredModel, type Model } from "../gen/coagent/v1/coagent_pb";
import { C } from "./configuration";
import { Kind, waitsFor, type Change } from "./differences";
import { S } from "./store";

export type ModelRow = {
  model: ConfiguredModel;
  /** The catalog's facts; the server has them for the models in use. */
  known?: Model;
  change?: Change;
  /** Still drawn while held, although neither configuration has this model. */
  gone?: boolean;
  isDefault: boolean;
  becomesDefault: boolean;
};

export const savedModels = () => C.value?.saved?.models ?? [];

export function configuredChoices(): Model[] {
  const rows = modelRows();
  return rows.length ? rows.map(({ model, known }) => known ?? create(ModelSchema, { id: model.id })) : S.models;
}

/** The saved models and the removed ones that runs can use until the restart, with the default in use and the saved one. */
export function modelRows(): ModelRow[] {
  const saved = savedModels();
  const ids = new Set(saved.map((model) => model.id));
  const removed = (C.value?.inUse?.models ?? []).filter((model) => !ids.has(model.id));
  const known = new Map(S.models.map((model) => [model.id, model]));
  const pending = C.value?.pending ?? [];
  const wanted = C.value?.saved?.defaultModel;
  const used = C.value?.inUse?.defaultModel ?? wanted;
  return [...saved, ...removed].map((model) => ({
    model,
    known: known.get(model.id),
    change: waitsFor(pending, Kind.MODEL, model.id),
    isDefault: model.id === used,
    becomesDefault: model.id === wanted && wanted !== used,
  }));
}

function distance(a: string, b: string): number {
  let row = Array.from({ length: b.length + 1 }, (_, i) => i);
  for (let i = 1; i <= a.length; i++) {
    const next = [i];
    for (let j = 1; j <= b.length; j++) {
      next.push(Math.min(next[j - 1] + 1, row[j] + 1, row[j - 1] + Number(a[i - 1] !== b[j - 1])));
    }
    row = next;
  }
  return row[b.length];
}

/** The offered id a mistyped one probably means; empty when none is close. */
export function nearest(id: string, offered: string[]): string {
  const [best] = offered.map((other) => ({ other, far: distance(id, other) })).sort((a, b) => a.far - b.far);
  return best && best.far <= Math.max(2, id.length / 4) ? best.other : "";
}
