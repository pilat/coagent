import { useRef, type ReactNode } from "react";
import { Autocomplete } from "@mantine/core";
import type { Pipeline, PipelineProblem } from "../gen/coagent/v1/coagent_pb";
import { C } from "../lib/configuration";
import { P } from "../lib/pipelines";
import { StartFacts } from "./StartFacts";
import { SettingsPanel } from "./SettingsPanel";

type Props = {
  pipeline: Pipeline;
  images?: string[];
  onChange: (pipeline: Pipeline, kind?: string) => void;
  problems: PipelineProblem[];
  onClose: () => void;
  children: ReactNode;
};

export function StartPanel({ pipeline, images = [], onChange, problems, onClose, children }: Props) {
  const picking = useRef(false);
  return (
    <SettingsPanel title="Run starts" onClose={onClose} problems={problems}>
      <Autocomplete
        label="Image"
        data={[...new Set([...P.pipelines.map(({ image }) => image), ...images].filter(Boolean))]}
        value={pipeline.image}
        placeholder={C.value?.inUse?.defaultBoxImage}
        description={
          pipeline.image
            ? "The first run downloads it if the server does not have it. It must have bash and git."
            : "Runs work in the default image."
        }
        onOptionSubmit={() => {
          picking.current = true;
        }}
        onChange={(image) => {
          onChange({ ...pipeline, image }, picking.current ? undefined : "image");
          picking.current = false;
        }}
      />
      <StartFacts {...pipeline} />
      {children}
    </SettingsPanel>
  );
}
