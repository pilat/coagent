import { Autocomplete, Button, NumberInput, Select, TagsInput, Text } from "@mantine/core";
import { useEffect, useState } from "react";
import type { ConfiguredModel, Provider } from "../gen/coagent/v1/coagent_pb";
import { handleApiError } from "../lib/client";
import { changeConfiguration, providerModels, useConfigurationAct } from "../lib/configuration";
import { nearest, savedModels } from "../lib/configuredModels";
import { modelName } from "../lib/models";
import { savedProviders } from "../lib/providers";
import { S } from "../lib/store";
import { showRow } from "../ui/DataTable";
import { SAVED_NOTE, SidePanelForm } from "../ui/SidePanel";
import { Note, Waiting } from "../ui/States";
import { failureOf } from "./ConnectionTest";

type Offer = { ids: string[]; error: string };

/** The models a provider offers, to pick an id from; typing one by hand always works. */
function useOffered(provider?: Provider): Offer | null {
  const [offered, setOffered] = useState<Offer | null>(null);
  const { name = "", driver = "" } = provider ?? {};
  const identity = JSON.stringify(provider);
  useEffect(() => {
    let dead = false;
    setOffered(null);
    if (name) {
      providerModels({ name, driver }).then(
        (ids) => dead || setOffered({ ids: [...new Set(ids)].sort(), error: "" }),
        (err) => dead || setOffered({ ids: [], error: failureOf(handleApiError(err)).headline }),
      );
    }
    return () => {
      dead = true;
    };
  }, [name, driver, identity]);
  return offered;
}

function offerText(offered: Offer | null, provider: string): string {
  if (!provider) return "Pick a provider first.";
  if (!offered) return "Asking the provider for its models…";
  if (offered.error) return `The list could not be read, type the id. ${offered.error}`;
  return offered.ids.length ? `${offered.ids.length} models are offered; type to search.` : "Type the id; the provider has no list.";
}

const NOT_IN_CATALOG = /not present in its catalog/i;

export function refusedModel(id: string, provider: string, text: string): string {
  return NOT_IN_CATALOG.test(text) ? `${id} is not in the catalog of ${provider}. Pick a model from the list.` : text;
}

type IdProps = {
  provider: string;
  offered: Offer | null;
  id: string;
  refusal: string;
  unavailable: string;
  autoFocus: boolean;
  onId: (id: string) => void;
};

function ModelIdField({ provider, offered, id, refusal, unavailable, autoFocus, onId }: IdProps) {
  const [left, setLeft] = useState(false);
  const ids = offered?.ids ?? [];
  const configured = new Set(savedModels().map((model) => model.id));
  const wanted = id.trim();
  const unknown = left && !!wanted && ids.length > 0 && !ids.includes(wanted) && !configured.has(wanted);
  const meant = unknown ? nearest(wanted, ids) : "";
  let error;
  if (configured.has(wanted)) error = "This model is added already";
  else if (refusal) error = refusedModel(wanted, provider, refusal);
  return (
    <div>
      <Autocomplete
        label="Model"
        description={unavailable || offerText(offered, provider)}
        error={error}
        data={ids.map((value) => ({ value, disabled: configured.has(value) }))}
        renderOption={({ option }) => (
          <>
            {option.value}
            {configured.has(option.value) ? <Text span size="xs" c="dimmed" ml="auto">added</Text> : null}
          </>
        )}
        limit={50}
        rightSection={provider && !unavailable && !offered ? <Waiting text="" /> : null}
        value={id}
        onChange={(value) => {
          setLeft(false);
          onId(value);
        }}
        onBlur={() => setLeft(true)}
        data-autofocus={autoFocus || undefined}
      />
      {unknown && !error ? (
        <Text size="xs" c="var(--ui-tone-busy)" mt={6}>
          {provider} does not offer {wanted}.{" "}
          {meant ? (
            <>
              Did you mean{" "}
              <Button variant="subtle" size="compact-xs" onClick={() => onId(meant)}>
                {meant}
              </Button>
              ?
            </>
          ) : null}
        </Text>
      ) : null}
      {refusal && error !== refusal ? (
        <Text component="details" size="xs" c="dimmed" mt={6} style={{ whiteSpace: "pre-wrap" }}>
          <summary>Details</summary>
          {refusal}
        </Text>
      ) : null}
    </div>
  );
}

type Props = { model?: ConfiguredModel; provider?: string; onClose: () => void };

export function ModelForm({ model, provider: preset, onClose }: Props) {
  const providers = savedProviders().map((entry) => entry.name);
  const first = preset ?? (providers.length === 1 ? providers[0] : "");
  const [provider, setProvider] = useState(model?.provider ?? first);
  const [id, setId] = useState(model?.id ?? "");
  const [tags, setTags] = useState(model?.tags ?? []);
  const [timeout, setTimeout] = useState(model?.timeoutSeconds || "");
  const value = { id: model?.id ?? id.trim(), provider, tags, timeoutSeconds: Number(timeout) || 0 };
  const compared = JSON.stringify({ ...value, tags: [...tags].sort() });
  const [before] = useState(compared);
  const { busy, refusal, run, clear } = useConfigurationAct(
    (revision) => changeConfiguration({ case: "putModel", value }, revision),
    () => {
      onClose();
      showRow(value.id);
    },
  );
  const chosen = savedProviders().find((entry) => entry.name === provider);
  const unavailable = provider && !chosen ? `${provider} is not in the saved providers. Pick another provider.` : "";
  const offered = useOffered(model ? undefined : chosen);
  const taken = !model && savedModels().some((other) => other.id === value.id);
  const changed = compared !== before;
  const aboutModel = !model && refusal && !refusal.stale && !refusal.general ? refusal.text : "";
  const stale = !!model && !!S.models.find((known) => known.id === model.id)?.catalogStale;
  return (
    <SidePanelForm
      opened
      onClose={onClose}
      title={model ? `Edit ${modelName(model.id)}` : "Add a model"}
      submitLabel="Save"
      ready={!!chosen && !!value.id && !taken && changed}
      dirty={changed}
      busy={busy}
      error={aboutModel ? "" : (refusal?.text ?? "")}
      note={busy ? "Checking the model in the catalog…" : SAVED_NOTE}
      onSubmit={() => void run()}
    >
      {stale ? <Note tone="busy">{staleText(provider)}</Note> : null}
      {model && unavailable ? <Note tone="busy">{unavailable}</Note> : null}
      <Select
        label="Provider"
        placeholder="Pick a provider"
        allowDeselect={false}
        data={providers}
        value={provider || null}
        onChange={(name) => {
          const next = name ?? "";
          if (aboutModel && next !== provider) clear();
          setProvider(next);
        }}
        data-autofocus={(!model && !first) || undefined}
      />
      {model ? null : (
        <ModelIdField
          provider={provider}
          offered={offered}
          id={id}
          refusal={aboutModel}
          unavailable={unavailable}
          autoFocus={!!first}
          onId={(next) => {
            if (aboutModel && next.trim() !== value.id) clear();
            setId(next);
          }}
        />
      )}
      <TagsInput
        label="Tags (optional)"
        description="Subagents and apps can choose this model only by a tag."
        placeholder={tags.length ? "" : "fast"}
        data={[...new Set(savedModels().flatMap((other) => other.tags))].sort()}
        value={tags}
        onChange={setTags}
        acceptValueOnBlur
        data-autofocus={!!model || undefined}
      />
      <NumberInput
        label="Time limit for one answer, seconds (optional)"
        placeholder="600"
        min={1}
        allowDecimal={false}
        value={timeout}
        onChange={setTimeout}
      />
      {chosen?.driver === "openrouter" ? (
        <Text size="xs" c="dimmed">
          Routing rules of OpenRouter are kept as they are; they are written in config.yaml on the server.
        </Text>
      ) : null}
    </SidePanelForm>
  );
}

export const staleText = (provider: string) =>
  `${provider} no longer lists this model. Its window and prices are the last known ones, and calls to it may fail. Choose another model.`;
