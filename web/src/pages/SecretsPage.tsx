import { Badge, Code, Group, Table, Text } from "@mantine/core";
import { useState } from "react";
import type { Secret } from "../gen/coagent/v1/coagent_pb";
import { discovery } from "../lib/client";
import { useReread } from "../lib/useReread";
import { PageFrame } from "./PageFrame";

export function SecretTable({ secrets }: { secrets: Secret[] }) {
  return (
    <Table.ScrollContainer minWidth={600}>
      <Table>
        <Table.Thead>
          <Table.Tr>
            <Table.Th>Name</Table.Th>
            <Table.Th>Sent only to</Table.Th>
          </Table.Tr>
        </Table.Thead>
        <Table.Tbody>
          {secrets.map((secret) => (
            <Table.Tr key={secret.name}>
              <Table.Td>
                <Code>{secret.name}</Code>
              </Table.Td>
              <Table.Td>
                <Group gap="xs">
                  {secret.hosts.map((host) => (
                    <Badge key={host} variant="light" tt="none">
                      {host}
                    </Badge>
                  ))}
                </Group>
              </Table.Td>
            </Table.Tr>
          ))}
        </Table.Tbody>
      </Table>
    </Table.ScrollContainer>
  );
}

export function SecretsPage() {
  const [secrets, setSecrets] = useState<Secret[] | null>(null);
  const error = useReread(async (signal) => {
    setSecrets((await discovery.listSecrets({}, { signal })).secrets);
    return true;
  }, []);
  return (
    <PageFrame
      title="Secrets"
      error={error}
      loading={!secrets && !error}
      empty={secrets && !secrets.length ? "No secrets are listed in box.secrets." : null}
      actions={null}
    >
      <Text>
        A box gets a virtual key for each secret, never its value. The server puts the value into requests to the hosts
        listed here. Names and hosts are set in <Code>box.secrets</Code>, values in the secrets file on the server.
      </Text>
      {secrets?.length ? <SecretTable secrets={secrets} /> : null}
    </PageFrame>
  );
}
