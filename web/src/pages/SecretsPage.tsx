import { Group } from "@mantine/core";
import { IconKey } from "@tabler/icons-react";
import { useState } from "react";
import type { Secret } from "../gen/coagent/v1/coagent_pb";
import { discovery } from "../lib/client";
import { useReread } from "../lib/useReread";
import { Card } from "../ui/Card";
import { DataTable } from "../ui/DataTable";
import { Page } from "../ui/Page";
import { Empty, Loading } from "../ui/States";
import { MonoValue, Tag } from "../ui/Values";

export function SecretTable({ secrets }: { secrets: Secret[] }) {
  if (!secrets.length) return <Empty icon={IconKey}>No secrets are listed in box.secrets.</Empty>;
  return (
    <DataTable<Secret>
      rows={secrets}
      rowKey={(secret) => secret.name}
      columns={[
        { title: "Name", width: "35%", cell: ({ name }) => <MonoValue copy="Copy the name">{name}</MonoValue> },
        {
          title: "Sent only to",
          cell: ({ hosts }) => (
            <Group gap={6}>
              {hosts.map((host) => (
                <Tag key={host}>{host}</Tag>
              ))}
            </Group>
          ),
        },
      ]}
    />
  );
}

export function SecretsPage() {
  const [secrets, setSecrets] = useState<Secret[] | null>(null);
  const error = useReread(async (signal) => {
    setSecrets((await discovery.listSecrets({}, { signal })).secrets);
    return true;
  }, []);
  return (
    <Page
      title="Secrets"
      error={error}
      description={
        <>
          A box gets a virtual key for each secret, never its value. The server puts the value into requests to the
          hosts listed here. Names and hosts are set in <MonoValue>box.secrets</MonoValue>, values in the secrets file on
          the server.
        </>
      }
    >
      {secrets?.length || !error ? <Card flush>{secrets ? <SecretTable secrets={secrets} /> : <Loading />}</Card> : null}
    </Page>
  );
}
