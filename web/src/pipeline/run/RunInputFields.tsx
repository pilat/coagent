import { Textarea } from "@mantine/core";
import type { RefObject } from "react";
import type { Pipeline } from "../../gen/coagent/v1/coagent_pb";

type Props = {
  fields: Pipeline["inputs"];
  inputs: Record<string, string>;
  first: RefObject<HTMLTextAreaElement | null>;
  autofocus: boolean;
  onEdit: (name: string, value: string) => void;
};

export function RunInputFields({ fields, inputs, first, autofocus, onEdit }: Props) {
  return fields.map(({ name, help, required, multiline }, index) => (
    <Textarea
      key={name}
      ref={index === 0 ? first : undefined}
      label={name}
      description={help}
      withAsterisk={required}
      aria-required={required}
      data-autofocus={index === 0 && autofocus ? true : undefined}
      autosize
      minRows={multiline ? 5 : 1}
      maxRows={multiline ? 12 : 4}
      value={inputs[name]}
      onChange={(event) => onEdit(name, event.currentTarget.value)}
    />
  ));
}
