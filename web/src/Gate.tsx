import { Box, Button, PasswordInput, Stack, Text } from "@mantine/core";
import { IconArrowRight } from "@tabler/icons-react";
import { useState, type FormEvent } from "react";
import { saveToken } from "./lib/token";
import { Brand, SchemeButton } from "./Shell";
import css from "./shell.module.css";
import { Card } from "./ui/Card";
import { ErrorNote } from "./ui/States";
import { MonoValue } from "./ui/Values";

export function Gate({ notice }: { notice: string | null }) {
  const [value, setValue] = useState("");
  const token = value.trim();
  const isHash = /^[0-9a-f]{64}$/i.test(token);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (token && !isHash) saveToken(token);
  };
  return (
    <main className={`${css.main} ${css.gate}`}>
      <Box component="h1" m={0}>
        <Brand />
      </Box>
      <form className={css.gateCard} onSubmit={submit}>
        <Card title="Sign in" actions={<SchemeButton />}>
          <Stack gap={16}>
            <Text size="sm" lh={1.8} c="dimmed">
              Run <MonoValue>coagent web</MonoValue> and open the link it prints, or paste the token from{" "}
              <MonoValue>~/.coagent/web/token</MonoValue> (or one from <MonoValue>{"coagent token <id>"}</MonoValue>).
              It stays in this browser&apos;s localStorage.
            </Text>
            {notice ? <ErrorNote>{notice}</ErrorNote> : null}
            <PasswordInput
              label="Token"
              autoComplete="off"
              value={value}
              error={isHash && "That is the token_sha256 from the config. Paste the token itself: it starts with coagent_."}
              onChange={(e) => setValue(e.currentTarget.value)}
              autoFocus
            />
            <Button type="submit" size="sm" fullWidth disabled={!token || isHash} rightSection={<IconArrowRight size={15} />}>
              Sign in
            </Button>
          </Stack>
        </Card>
      </form>
    </main>
  );
}
