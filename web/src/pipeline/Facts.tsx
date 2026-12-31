import { Text } from "@mantine/core";
import type { Pipeline } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { fullDate } from "../lib/format";
import { blockNamed, connectionId, isAi, kindName } from "../lib/pipeline";
import { tsDate } from "../lib/store";
import { PanelBeside } from "../ui/SidePanel";
import { Details, type Detail } from "../ui/Values";
import { connectionWords } from "./connectionWords";
import { START_ID } from "./drawing";
import css from "./drawing.module.css";

type Facts = { title: string; rows: Detail[] };

const text = (value: string, mono = false) => (
  <pre className={css.text} style={mono ? { fontFamily: "var(--mantine-font-family-monospace)" } : undefined}>
    {value || "Not set"}
  </pre>
);

function factsOfStart({ image, inputs, schedules }: Pipeline): Facts {
  const defaultImage = C.value?.inUse?.defaultBoxImage;
  const asks = inputs.map(({ name, required, multiline, help }) => ({
    name: `Input ${name}`,
    value: text([
      required ? "Required" : "Optional",
      multiline ? "Multiline" : "Single line",
      help,
    ].filter(Boolean).join("\n")),
  }));
  const planned = schedules.map(({ cron, timeZone, paused, inputs, nextAt, lastRunId, note }) => ({
    name: `Schedule ${cron}`,
    value: text([
      timeZone || "UTC",
      paused ? "Paused" : "Active",
      ...Object.entries(inputs).map(([name, value]) => `${name}: ${value}`),
      nextAt ? `Next start (your time): ${fullDate(tsDate(nextAt)!)}` : "",
      lastRunId ? `Last run: #${lastRunId}` : "",
      note,
    ].filter(Boolean).join("\n")),
  }));
  return {
    title: "Run starts",
    rows: [
      { name: "Image", value: image || `default${defaultImage ? ` · ${defaultImage}` : ""}` },
      ...asks,
      ...planned,
    ],
  };
}

function factsOf(pipeline: Pipeline, id: string): Facts | null {
  if (id === START_ID) return factsOfStart(pipeline);
  const connection = pipeline.connections.find((c) => connectionId(c) === id);
  if (connection) {
    const { from, to } = connection;
    return { title: `${from || "Start"} to ${to}`, rows: [{ name: "Follows", value: connectionWords(connection) }] };
  }
  const block = blockNamed(pipeline, id);
  if (!block) return null;
  const { name, kind, ai, script, runningModel, runningEffort } = block;
  const title = `${name}, ${kindName(kind)}`;
  if (!isAi(block)) return { title, rows: [{ name: "Script", value: text(script, true) }] };
  return {
    title,
    rows: [
      { name: "Model", value: ai?.model || "Default model" },
      { name: "Effort", value: ai?.effort || "The model's own" },
      { name: "Runs on", value: [runningModel, runningEffort].filter(Boolean).join(", ") || "Unknown" },
      { name: "Message", value: text(ai?.message ?? "") },
      { name: "Instructions", value: text(ai?.instructions ?? "") },
    ],
  };
}

/** What is known about the chosen part of a pipeline, as text. */
export function FactsPanel({ pipeline, id, onClose }: { pipeline: Pipeline; id: string; onClose: () => void }) {
  const facts = factsOf(pipeline, id);
  if (!facts) return null;
  return (
    <PanelBeside title={facts.title} onClose={onClose}>
      {facts.rows.length ? <Details rows={facts.rows} /> : <Text size="sm">Nothing is set here.</Text>}
    </PanelBeside>
  );
}
