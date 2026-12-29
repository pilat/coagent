import { Box, Button, PasswordInput, Stack, Text } from "@mantine/core";
import { IconArrowRight } from "@tabler/icons-react";
import { useState, type FormEvent } from "react";
import { useTabTitle } from "./lib/tabTitle";
import { saveToken } from "./lib/token";
import { Brand, SchemeButton } from "./Shell";
import css from "./shell.module.css";
import { Card } from "./ui/Card";
import { ErrorNote } from "./ui/States";
import { MonoValue } from "./ui/Values";

export function Gate({ notice }: { notice: string | null }) {
  useTabTitle("Sign in · coagent");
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
            <Text size="sm" lh={1.8}>
              On the host, run <MonoValue>coagent web</MonoValue> and open the link it prints.
            </Text>
            {notice ? <ErrorNote>{notice}</ErrorNote> : null}
            <PasswordInput
              label="Or paste a token here"
              descriptionProps={{ lh: 1.9, mb: 8 }}
              description={
                <>
                  It is in <MonoValue>~/.coagent/web/token</MonoValue> on the host;{" "}
                  <MonoValue>{"coagent token <id>"}</MonoValue> makes another one. This browser keeps it until you sign out.
                </>
              }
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
