import { Button, Group, TextInput } from "@mantine/core";
import { useState } from "react";
import { boxSecretReason, kindOf, type Draft } from "../lib/providers";
import { SecretNameSelect } from "../ui/SecretNameSelect";
import { Note } from "../ui/States";
import css from "./pages.module.css";

type FieldsProps = {
  draft: Draft;
  keyInFile: boolean;
  edited: boolean;
  edit: (part: Partial<Draft>) => void;
  onSearch: (text: string) => void;
  onReplacing: (replacing: boolean) => void;
};

function KeyField({ draft, keyInFile, edited, edit, onSearch, onReplacing }: FieldsProps) {
  const [replacing, setReplacing] = useState(false);
  if (keyInFile && !replacing) {
    return (
      <div>
        <div className={css.fieldLabel}>Key</div>
        <Group justify="space-between">
          Written in config.yaml itself, not shown
          <Button
            variant="default"
            data-autofocus
            onClick={() => {
              setReplacing(true);
              onReplacing(true);
            }}
          >
            Use a name from the secrets file
          </Button>
        </Group>
      </div>
    );
  }
  const keep = () => {
    edit({ keySecret: "" });
    onSearch("");
    setReplacing(false);
    onReplacing(false);
  };
  return (
    <>
      <SecretNameSelect
        forProvider
        label="Key"
        value={draft.keySecret}
        onChange={(keySecret) => edit({ keySecret })}
        onSearchChange={onSearch}
        taken={boxSecretReason}
        autoFocus={edited}
      />
      {keyInFile ? (
        <Note tone="busy">
          Saving removes the key from config.yaml. Make sure the secrets file has it.{" "}
          <Button variant="subtle" size="compact-xs" onClick={keep}>Keep it as it is</Button>
        </Note>
      ) : null}
    </>
  );
}

function UrlField({ draft, edit }: FieldsProps) {
  return (
    <TextInput
      label="Base URL"
      description="The address of the API, usually ending in /v1."
      placeholder="https://"
      value={draft.baseUrl}
      onChange={(e) => edit({ baseUrl: e.currentTarget.value })}
    />
  );
}

/** Only the fields that the kind takes. */
export function KindFields(props: FieldsProps) {
  const { draft, edit } = props;
  const kind = kindOf(draft.driver);
  if (!kind) return null;
  return (
    <>
      {kind.key ? (
        <KeyField {...props} />
      ) : (
        <TextInput
          label="Service account file"
          description="The path of the JSON file on the server."
          placeholder="/etc/coagent/vertex.json"
          value={draft.saFile}
          onChange={(e) => edit({ saFile: e.currentTarget.value })}
        />
      )}
      {kind.url ? <UrlField {...props} /> : null}
      {kind.value === "openrouter" ? null : (
        <details className={css.advanced} open={!!draft.catalog || undefined}>
          <summary>Advanced</summary>
          <TextInput
            label="Price source (optional)"
            description="The section of models.dev to read limits and prices from. Leave it empty for the usual one."
            value={draft.catalog}
            onChange={(e) => edit({ catalog: e.currentTarget.value })}
          />
        </details>
      )}
    </>
  );
}
