import { Select, TextInput } from "@mantine/core";
import { useState } from "react";
import type { Provider } from "../gen/coagent/v1/coagent_pb";
import { changeConfiguration, useConfigurationAct } from "../lib/configuration";
import { changeOf, complete, draftOf, freeName, KINDS, kindOf, likelyKey, savedProviders, type Draft } from "../lib/providers";
import { SAVED_NOTE, SidePanelForm } from "../ui/SidePanel";
import { TestButton, TestResult, useConnectionTest } from "./ConnectionTest";
import { KindFields } from "./ProviderFields";

/** What a new kind fills in: only what the operator has not typed. */
export function withKind(draft: Draft, driver: string, typed: Partial<Draft> = {}): Draft {
  return {
    ...draft,
    driver,
    name: typed.name ?? freeName(driver),
    baseUrl: typed.baseUrl ?? (kindOf(driver)?.start ?? ""),
    keySecret: typed.keySecret ?? likelyKey(driver),
    catalog: driver === draft.driver ? draft.catalog : "",
  };
}

type HeadProps = {
  draft: Draft;
  taken: boolean;
  onDriver: (driver: string) => void;
  onName: (name: string) => void;
};

/** A provider's kind and name are chosen once. */
function NewProviderFields({ draft, taken, onDriver, onName }: HeadProps) {
  return (
    <>
      <Select
        label="Kind"
        placeholder="Pick a kind"
        allowDeselect={false}
        data={KINDS.map(({ value, label }) => ({ value, label }))}
        value={draft.driver || null}
        onChange={(driver) => onDriver(driver ?? "")}
        data-autofocus
      />
      {draft.driver ? (
        <TextInput
          label="Name"
          description="Models refer to the provider by this name."
          error={taken ? "There is a provider with this name" : undefined}
          value={draft.name}
          onChange={(e) => onName(e.currentTarget.value)}
        />
      ) : null}
    </>
  );
}

export function ProviderForm({ provider, onClose }: { provider?: Provider; onClose: () => void }) {
  const [draft, setDraft] = useState(() => draftOf(provider));
  const [typed, setTyped] = useState<Partial<Draft>>({});
  const [before] = useState(() => JSON.stringify(draft));
  const [search, setSearch] = useState("");
  const [replacingKey, setReplacingKey] = useState(false);
  const keyInFile = provider?.keyInFile ?? false;
  const change = changeOf(draft, keyInFile, provider?.name);
  const { busy, refusal, run } = useConfigurationAct(
    (revision) => changeConfiguration({ case: "putProvider", value: change }, revision),
    onClose,
  );
  const connection = useConnectionTest(change);
  const taken = !provider && savedProviders().some((other) => other.name === change.name);
  const changed = JSON.stringify(draft) !== before;
  const ready = complete(draft, keyInFile && !replacingKey);
  const edit = (part: Partial<Draft>) => {
    setTyped((old) => ({ ...old, ...part }));
    setDraft((old) => ({ ...old, ...part }));
  };
  return (
    <SidePanelForm
      opened
      onClose={onClose}
      title={provider ? `Edit ${provider.name} · ${kindOf(provider.driver)?.label ?? provider.driver}` : "Add a provider"}
      submitLabel="Save"
      ready={ready && changed && !!change.name && !taken}
      dirty={changed || (!!search.trim() && search.trim() !== draft.keySecret)}
      busy={busy}
      error={refusal?.text ?? ""}
      note={busy ? "Checking the models of this provider in the catalog…" : SAVED_NOTE}
      footStart={<TestButton busy={connection.busy} disabled={!ready || busy} onClick={() => void connection.test()} />}
      status={<TestResult result={connection.result} />}
      onSubmit={() => void run()}
    >
      {provider ? null : (
        <NewProviderFields
          draft={draft}
          taken={taken}
          onDriver={(driver) => setDraft(withKind(draft, driver, typed))}
          onName={(name) => edit({ name })}
        />
      )}
      <KindFields
        draft={draft}
        keyInFile={keyInFile}
        edited={!!provider}
        onSearch={setSearch}
        onReplacing={setReplacingKey}
        edit={edit}
      />
    </SidePanelForm>
  );
}
