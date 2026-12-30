import { Select, TextInput } from "@mantine/core";
import { useState } from "react";
import type { Provider } from "../gen/coagent/v1/coagent_pb";
import { changeConfiguration, useConfigurationAct } from "../lib/configuration";
import { changeOf, complete, draftOf, freeName, KINDS, kindOf, likelyKey, savedProviders, type Draft } from "../lib/providers";
import { SAVED_NOTE, SidePanelForm } from "../ui/SidePanel";
import { TestButton, TestResult, useConnectionTest } from "./ConnectionTest";
import { KindFields } from "./ProviderFields";

/** What a new kind fills in: only what the operator has not typed. */
export function withKind(draft: Draft, driver: string): Draft {
  const typedName = draft.name && draft.name !== freeName(draft.driver);
  const typedUrl = draft.baseUrl && draft.baseUrl !== kindOf(draft.driver)?.start;
  return {
    ...draft,
    driver,
    name: typedName ? draft.name : freeName(driver),
    baseUrl: typedUrl ? draft.baseUrl : (kindOf(driver)?.start ?? ""),
    keySecret: draft.keySecret || likelyKey(driver),
  };
}

type HeadProps = { draft: Draft; taken: boolean; onDraft: (draft: Draft) => void };

/** A provider's kind and name are chosen once. */
function NewProviderFields({ draft, taken, onDraft }: HeadProps) {
  return (
    <>
      <Select
        label="Kind"
        placeholder="Pick a kind"
        allowDeselect={false}
        data={KINDS.map(({ value, label }) => ({ value, label }))}
        value={draft.driver || null}
        onChange={(driver) => onDraft(withKind(draft, driver ?? ""))}
        data-autofocus
      />
      {draft.driver ? (
        <TextInput
          label="Name"
          description="Models refer to the provider by this name."
          error={taken ? "There is a provider with this name" : undefined}
          value={draft.name}
          onChange={(e) => onDraft({ ...draft, name: e.currentTarget.value })}
        />
      ) : null}
    </>
  );
}

export function ProviderForm({ provider, onClose }: { provider?: Provider; onClose: () => void }) {
  const [draft, setDraft] = useState(() => draftOf(provider));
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
  return (
    <SidePanelForm
      opened
      onClose={onClose}
      title={provider ? `Edit ${provider.name} · ${kindOf(provider.driver)?.label ?? provider.driver}` : "Add a provider"}
      submitLabel="Save"
      ready={ready && changed && !!change.name && !taken}
      dirty={changed || !!search}
      busy={busy}
      error={refusal?.text ?? ""}
      note={busy ? "Checking the models of this provider in the catalog…" : SAVED_NOTE}
      footStart={<TestButton busy={connection.busy} disabled={!ready || busy} onClick={() => void connection.test()} />}
      status={<TestResult result={connection.result} />}
      onSubmit={() => void run()}
    >
      {provider ? null : <NewProviderFields draft={draft} taken={taken} onDraft={setDraft} />}
      <KindFields
        draft={draft}
        keyInFile={keyInFile}
        edited={!!provider}
        onSearch={setSearch}
        onReplacing={setReplacingKey}
        edit={(part) => setDraft((old) => ({ ...old, ...part }))}
      />
    </SidePanelForm>
  );
}
