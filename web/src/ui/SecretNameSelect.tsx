import { Group, Select, Text } from "@mantine/core";
import { useState } from "react";
import { C } from "../lib/configuration";
import { MonoValue } from "./Values";

const FILE = "~/.coagent/secrets";

type Props = {
  label: string;
  value: string;
  onChange: (name: string) => void;
  /** Lets the owning form protect a search that has not selected a name. */
  onSearchChange?: (search: string) => void;
  /** Why a name cannot be picked here; empty when it can. */
  taken: (name: string) => string;
  error?: string;
  autoFocus?: boolean;
  forProvider?: boolean;
};

/** Picks an entry of the server's secrets file by its name. There is no way to type or see a value. */
export function SecretNameSelect({ label, value, onChange, onSearchChange, taken, error, autoFocus, forProvider }: Props) {
  const [search, setSearch] = useState("");
  const allowed = forProvider ? C.value?.providerKeyNames ?? [] : C.value?.secretNames ?? [];
  const names = [...new Set([...(C.value?.secretNames ?? []), ...(C.value?.providerKeyNames ?? [])])].sort();
  function reasonOf(name: string): string {
    const used = taken(name);
    if (used) return used;
    if (allowed.includes(name)) return "";
    return forProvider ? "cannot be used by a provider" : "cannot be used in boxes";
  }
  const reasons = new Map(names.map((name) => [name, reasonOf(name)]));
  const missing = search.trim();
  return (
    <div>
      <Select
        label={label}
        description="Names in the server's secrets file. The value never leaves the server."
        placeholder="Pick a name"
        nothingFoundMessage={
          missing
            ? `${missing} is not in ${FILE}. Add the line ${missing}=value there; the name appears here within a few seconds.`
            : "The secrets file has no entry that can be used."
        }
        searchable
        data={[...reasons].map(([name, reason]) => ({ value: name, label: name, disabled: !!reason }))}
        renderOption={({ option }) => (
          <Group justify="space-between" wrap="nowrap" w="100%">
            <span>{option.label}</span>
            <Text size="xs" c="dimmed">
              {reasons.get(option.value)}
            </Text>
          </Group>
        )}
        value={value || null}
        searchValue={search}
        onSearchChange={(search) => {
          setSearch(search);
          onSearchChange?.(search);
        }}
        onChange={(name) => {
          setSearch(name ?? "");
          onSearchChange?.("");
          onChange(name ?? "");
        }}
        error={error}
        data-autofocus={autoFocus || undefined}
      />
      <Text size="xs" c="dimmed" mt={6}>
        A new one is a line <MonoValue>NAME=value</MonoValue> in <MonoValue copy="Copy path">{FILE}</MonoValue> on the server.
      </Text>
    </div>
  );
}

/** How to replace a value: the file is outside the configuration, so nothing here can say that it changed. */
export function ReplaceValueHint() {
  return (
    <>
      To replace a value, change its line in <MonoValue copy="Copy path">{FILE}</MonoValue> on the server, then run{" "}
      <MonoValue copy="Copy command">coagent restart</MonoValue> there.
    </>
  );
}
