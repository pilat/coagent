import { Select } from "@mantine/core";
import { useState } from "react";
import { C, changeConfiguration, useConfigurationAct } from "../lib/configuration";
import { savedModels } from "../lib/configuredModels";
import { modelName } from "../lib/models";
import { S } from "../lib/store";
import { ConfirmDialog } from "../ui/ConfirmDialog";

/** What the live runs that use the model do after the restart. */
export function removalText(runs: number, goesOn: string): string {
  if (runs === 0) return "No live run uses it.";
  const subject = runs === 1 ? "run uses it. After the restart it goes" : "runs use it. After the restart they go";
  return `${runs} live ${subject} on with the default model, ${goesOn}.`;
}

/** Removing the default first makes another model the default, so nothing changes unseen. */
export function RemoveModel({ id, onClose }: { id: string; onClose: () => void }) {
  const others = savedModels().filter((model) => model.id !== id);
  const [next, setNext] = useState(others[0]?.id ?? "");
  const isDefault = C.value?.saved?.defaultModel === id;
  const { busy, refusal, run } = useConfigurationAct(async (revision) => {
    if (!isDefault) return changeConfiguration({ case: "removeModel", value: id }, revision);
    const refused = await changeConfiguration({ case: "defaultModel", value: next }, revision);
    if (refused) return refused;
    const kept = await changeConfiguration({ case: "removeModel", value: id });
    // The first act has moved the file on, so another try is made for the file as it is now.
    return kept && { ...kept, stale: true };
  }, onClose);
  const runs = [...S.roots.values()].filter((root) => root.model === id).length;
  const goesOn = isDefault ? next : (C.value?.saved?.defaultModel ?? "");
  return (
    <ConfirmDialog
      opened
      title={`Remove the model ${modelName(id)}?`}
      confirm="Remove model"
      destructive
      busy={busy}
      blocked={isDefault && !next}
      error={refusal?.text}
      onConfirm={() => void run()}
      onClose={onClose}
    >
      {isDefault ? (
        <Select
          label="New default"
          description="This is the default model. Runs without a choice of their own get the new one after the restart."
          allowDeselect={false}
          data={others.map((model) => ({ value: model.id, label: modelName(model.id) }))}
          value={next || null}
          onChange={(value) => setNext(value ?? "")}
        />
      ) : null}
      <div>{removalText(runs, modelName(goesOn))}</div>
    </ConfirmDialog>
  );
}
