import { Button, Text } from "@mantine/core";
import { IconAlertTriangle, IconCheck, IconPlugConnected } from "@tabler/icons-react";
import { useEffect, useState } from "react";
import { handleApiError } from "../lib/client";
import { providerModels, refusalText, restarting } from "../lib/configuration";
import { count } from "../lib/differences";
import { hhmm } from "../lib/store";
import css from "./pages.module.css";

export type Result = { ok: boolean; headline: string; step: string };

/** The server says what happened and, after a semicolon, what to do. */
export function failureOf(text: string): Result {
  const [headline, ...step] = text.split("; ");
  return { ok: false, headline: `${refusalText(headline)}.`, step: step.length ? `${refusalText(step.join("; "))}.` : "" };
}

export function successOf(driver: string, models: number, at: Date): Result {
  const who = driver === "google-sa" ? "Google accepts the service account" : "Accepted";
  return { ok: true, headline: `${who} at ${hhmm(at)}${driver === "google-sa" ? "" : ` · ${count(models, "model")}`}`, step: "" };
}

/** Tries a provider from the server. The answer belongs to what was tried: once `shown` differs, it is dropped. */
export function useConnectionTest(provider: Parameters<typeof providerModels>[0], shown: unknown = provider) {
  const tried = JSON.stringify(shown);
  const [busy, setBusy] = useState(false);
  const [answer, setAnswer] = useState<{ tried: string; result: Result } | null>(null);
  useEffect(() => setAnswer(null), [tried]);
  const test = async () => {
    setBusy(true);
    let result: Result;
    try {
      const models = await providerModels(provider);
      result = successOf(provider.driver ?? "", models.length, new Date());
    } catch (err) {
      result = failureOf(handleApiError(err));
    }
    setAnswer({ tried, result });
    setBusy(false);
  };
  return { busy, test, result: answer?.tried === tried ? answer.result : null };
}

type ButtonProps = { busy: boolean; disabled?: boolean; onClick: () => void };

export function TestButton({ busy, disabled, onClick }: ButtonProps) {
  return (
    <Button
      variant="default"
      leftSection={<IconPlugConnected size={13} stroke={1.5} />}
      disabled={disabled || busy || restarting()}
      onClick={onClick}
    >
      {busy ? "Testing…" : "Test connection"}
    </Button>
  );
}

export function TestResult({ result }: { result: Result | null }) {
  if (!result) return null;
  const ResultIcon = result.ok ? IconCheck : IconAlertTriangle;
  return (
    <div className={css.testResult} data-ok={result.ok || undefined} role="status">
      <ResultIcon size={15} stroke={1.8} aria-hidden />
      <div>
        {result.headline}
        {result.step ? <Text size="xs" c="dimmed">{result.step}</Text> : null}
      </div>
    </div>
  );
}
