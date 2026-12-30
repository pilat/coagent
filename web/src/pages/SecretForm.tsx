import { TagsInput } from "@mantine/core";
import { useRef, useState } from "react";
import { savedHosts } from "../lib/boxSecrets";
import { C, changeConfiguration, useConfigurationAct } from "../lib/configuration";
import { cleanHost, isHost } from "../lib/hosts";
import { providerOfKey } from "../lib/providers";
import { SAVED_NOTE, SidePanelForm } from "../ui/SidePanel";
import { SecretNameSelect } from "../ui/SecretNameSelect";
import { showRow } from "../ui/DataTable";

/** Adds a secret, or changes the hosts of the named one. There is no field for a value: it stays on the server. */
export function SecretForm({ name: edited, onClose }: { name?: string; onClose: () => void }) {
  const [before] = useState(() => (edited ? savedHosts(edited) : []));
  const [name, setName] = useState(edited ?? "");
  const [hosts, setHosts] = useState(before);
  const [refusedHost, setRefusedHost] = useState("");
  const [hostText, setHostText] = useState("");
  const [nameSearch, setNameSearch] = useState("");
  const hostInput = useRef<HTMLInputElement>(null);
  const { busy, refusal, run } = useConfigurationAct(
    (revision) => changeConfiguration({ case: "putBoxSecret", value: { name, hosts } }, revision),
    () => {
      onClose();
      showRow(name);
    },
  );
  const listed = new Set(C.value?.saved?.boxSecrets.map((secret) => secret.name));
  const changed = [...hosts].sort().join() !== [...before].sort().join();
  const typing = !!hostText.trim() || !!refusedHost || (!!nameSearch.trim() && nameSearch.trim() !== name);
  const enter = (entered: string[]) => {
    const cleaned = entered.map(cleanHost).filter(Boolean);
    setHosts([...new Set(cleaned.filter(isHost))]);
    setRefusedHost(cleaned.find((host) => !isHost(host)) ?? "");
  };
  const fieldRefusal = refusal && !refusal.stale && !refusal.general ? refusal.text : undefined;
  const aboutHost = fieldRefusal && /(?:DNS name|at least one host is required)$/.test(fieldRefusal) ? fieldRefusal : undefined;
  const aboutName = !edited && !aboutHost ? fieldRefusal : undefined;
  return (
    <SidePanelForm
      opened
      onClose={onClose}
      title={edited ? `Hosts of ${edited}` : "Add a secret"}
      submitLabel="Save"
      ready={!!name && hosts.length > 0 && changed}
      dirty={changed || name !== (edited ?? "") || typing}
      busy={busy}
      error={aboutName || aboutHost ? "" : (refusal?.text ?? "")}
      note={SAVED_NOTE}
      onSubmit={() => {
        if (refusedHost || hostText.trim()) hostInput.current?.focus();
        else void run();
      }}
    >
      {edited ? null : (
        <SecretNameSelect
          label="Name"
          value={name}
          onChange={setName}
          onSearchChange={setNameSearch}
          taken={(entry) => (listed.has(entry) ? "already added" : providerOfKey(entry))}
          error={aboutName}
          autoFocus
        />
      )}
      <TagsInput
        ref={hostInput}
        label="Sent only to"
        description="Host names, for example api.github.com. Press Enter after each. The value is sent to no other host."
        placeholder={hosts.length ? "" : "api.github.com"}
        error={
          refusedHost ? `${refusedHost} cannot be used. Name each host in full, for example events.pagerduty.com.` : aboutHost
        }
        value={hosts}
        onChange={enter}
        searchValue={hostText}
        onSearchChange={setHostText}
        onInput={() => setRefusedHost("")}
        splitChars={[",", " "]}
        acceptValueOnBlur
        data-autofocus={edited ? true : undefined}
      />
    </SidePanelForm>
  );
}
