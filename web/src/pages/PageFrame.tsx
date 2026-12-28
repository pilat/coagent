import { Alert, Group, Loader, Stack, Text, Title } from "@mantine/core";
import type { ReactNode } from "react";

export function PageFrame({ title, actions, error, loading, empty, children }: {
  title: string;
  actions: ReactNode;
  error: string | null;
  loading: boolean;
  empty: string | null;
  children: ReactNode;
}) {
  return (
    <Stack>
      <Group justify="space-between">
        <Title order={1} size="h2">
          {title}
        </Title>
        <Group>{actions}</Group>
      </Group>
      {error ? <Alert color="red">{error}</Alert> : null}
      {loading ? <Loader /> : null}
      {children}
      {!loading && !error && empty ? <Text c="dimmed">{empty}</Text> : null}
    </Stack>
  );
}
