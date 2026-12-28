import { Alert, Button, Center, Code, Paper, PasswordInput, Stack, Text, Title } from "@mantine/core";
import { useState, type FormEvent } from "react";
import { saveToken } from "./lib/token";

export function Gate({ notice }: { notice: string | null }) {
  const [value, setValue] = useState("");
  const token = value.trim();
  const isHash = /^[0-9a-f]{64}$/i.test(token);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (token && !isHash) saveToken(token);
  };
  return (
    <Center mih="100dvh" p="md">
      <Paper component="form" withBorder p="lg" w="100%" maw={440} onSubmit={submit}>
        <Stack>
          <Title order={1} size="h3">
            coagent
          </Title>
          <Text size="sm">
            Run <Code>coagent web</Code> and open the link it prints, or paste the token from{" "}
            <Code>~/.coagent/web/token</Code> (or one from <Code>coagent token &lt;id&gt;</Code>). It stays in this
            browser&apos;s localStorage.
          </Text>
          {notice ? <Alert color="red">{notice}</Alert> : null}
          <PasswordInput
            label="Token"
            autoComplete="off"
            value={value}
            error={isHash && "That is the token_sha256 from the config. Paste the token itself: it starts with coagent_."}
            onChange={(e) => setValue(e.currentTarget.value)}
            autoFocus
          />
          <Button type="submit" disabled={!token || isHash}>
            Sign in
          </Button>
        </Stack>
      </Paper>
    </Center>
  );
}
