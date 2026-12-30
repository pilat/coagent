import { Select } from "@mantine/core";
import { sessions } from "../lib/client";
import { restarting } from "../lib/configuration";
import { modelLabel, modelName } from "../lib/models";
import { S, emit, type Root } from "../lib/store";
import type { Act } from "./RunActions";
import css from "./composer.module.css";

const LATER = "Applies from the next answer.";

const effortLabel = (level: string) => `${level[0].toUpperCase()}${level.slice(1)} effort`;

/** Model and effort of a live run, at its message box: they hold from the next answer on. */
export function ModelSelect({ root, act }: { root: Root; act: Act }) {
  const levels = S.models.find((m) => m.id === root.model)?.effortLevels ?? [];
  const change = (model: string, effort: string) =>
    restarting() ? Promise.resolve(false) : act(async () => {
      await sessions.setSessionModel({ sessionId: root.id, model, effort });
      root.model = model;
      root.effort = effort;
      emit();
    });
  // A new model keeps the current effort when it accepts it, otherwise it starts on its own default.
  const pickModel = (id: string) => {
    const model = S.models.find((m) => m.id === id);
    let effort = model?.defaultEffort ?? "";
    if (model?.effortLevels.includes(root.effort)) effort = root.effort;
    void change(id, effort);
  };
  return (
    <>
      <Select
        w="fit-content"
        variant="unstyled"
        classNames={{ input: css.setting }}
        comboboxProps={{ width: 260, position: "top-start" }}
        aria-label="Model"
        disabled={restarting()}
        title={`${root.model}\n${LATER}`.trim()}
        placeholder={modelName(root.model) || "Default model"}
        data={S.models.map((m) => ({ value: m.id, label: modelLabel(m) }))}
        value={root.model || null}
        onChange={(id) => id && pickModel(id)}
      />
      {levels.length > 0 ? (
        <Select
          w="fit-content"
          variant="unstyled"
          classNames={{ input: css.setting }}
          comboboxProps={{ width: 150, position: "top-start" }}
          aria-label="Effort"
          disabled={restarting()}
          title={LATER}
          data={levels.map((level) => ({ value: level, label: effortLabel(level) }))}
          value={root.effort || null}
          onChange={(level) => level && void change(root.model, level)}
        />
      ) : null}
    </>
  );
}
