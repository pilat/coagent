import type { Model } from "../gen/coagent/v1/coagent_pb";
import { S } from "./store";

export const modelLabel = (model: Model) => model.displayName || model.name || model.id;

export function modelName(id: string): string {
  const model = S.models.find((m) => m.id === id);
  return model ? modelLabel(model) : id.slice(id.lastIndexOf("/") + 1);
}
