import { Select } from "@mantine/core";
import { useState } from "react";
import { BlockKind } from "../gen/coagent/v1/coagent_pb";
import { C, changeConfiguration, useConfigurationAct } from "../lib/configuration";
import { savedModels } from "../lib/configuredModels";
import { modelName } from "../lib/models";
import { allBlocks } from "../lib/pipeline";
import { P } from "../lib/pipelines";
import { projectList, projectName } from "../lib/projects";
import { S } from "../lib/store";
import { usePipelines } from "../lib/usePipelines";
import { ConfirmDialog } from "../ui/ConfirmDialog";
import { ReadError, Waiting } from "../ui/States";

/** What the live sessions that use the model do after the restart. */
export function removalText(sessions: number, goesOn: string): string {
  if (sessions === 0) return "No live session uses it.";
  const subject = sessions === 1 ? "session uses it. After the restart it goes" : "sessions use it. After the restart they go";
  return `${sessions} live ${subject} on with the default model, ${goesOn}.`;
}

/** Removing the default first makes another model the default, so nothing changes unseen. */
export function RemoveModel({ id, onClose }: { id: string; onClose: () => void }) {
  const folders = [...projectList(), ...P.pipelines].map(({ workDir }) => workDir);
  const read = usePipelines([...new Set(folders)]);
  const models = savedModels();
  const others = models.filter((model) => model.id !== id);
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
  const sessions = [...S.roots.values()].filter((root) => root.model === id).length;
  const goesOn = isDefault ? next : (C.value?.saved?.defaultModel ?? "");
  const usedBy = read.pipelines.flatMap((pipeline) =>
    allBlocks(pipeline)
      .filter((block) => {
        const selected = models.find((model) => model.id === block.ai?.model);
        return block.kind === BlockKind.AI && (selected?.id ?? C.value?.saved?.defaultModel) === id;
      })
      .map((block) => {
        const subject = `${pipeline.name} of ${projectName(pipeline.workDir)} uses it; its block ${block.name}`;
        const text = block.ai?.model === id
          ? `${subject} will run on the default model.`
          : `${subject} uses the default model and will follow its replacement.`;
        return { key: `${pipeline.id}:${block.name}`, text };
      }),
  );
  return (
    <ConfirmDialog
      opened
      title={`Remove the model ${modelName(id)}?`}
      confirm="Remove model"
      destructive
      busy={busy}
      blocked={
        (!read.ready && !read.error) ||
        (isDefault && !next)
      }
      error={refusal?.text}
      onConfirm={() => void run()}
      onClose={onClose}
    >
      {isDefault ? (
        <Select
          label="New default"
          description="This is the default model. AI blocks and sessions without a choice of their own get the new one after the restart."
          allowDeselect={false}
          data={others.map((model) => ({ value: model.id, label: modelName(model.id) }))}
          value={next || null}
          onChange={(value) => setNext(value ?? "")}
        />
      ) : null}
      <div>{removalText(sessions, modelName(goesOn))}</div>
      {usedBy.map(({ key, text }) => <div key={key}>{text}</div>)}
      {!read.ready && !read.error ? <Waiting text="Loading pipelines…" /> : null}
      {read.error ? (
        <ReadError onRetry={read.retry}>Cannot read the pipelines: {read.error}</ReadError>
      ) : null}
    </ConfirmDialog>
  );
}
