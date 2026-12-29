import { Button } from "@mantine/core";
import { ErrorNote } from "../ui/States";
import type { Log } from "./useLog";

/** What could not be read of the conversation; its first read is tried again by itself or at once. */
export function LogError({ log }: { log: Pick<Log, "error" | "loading"> & { retry: () => void } }) {
  if (!log.error) return null;
  return (
    <ErrorNote m={16} mb={0}>
      {log.error}
      {log.loading ? (
        <Button size="compact-sm" variant="light" color="red" ml="sm" onClick={log.retry}>
          Try again
        </Button>
      ) : null}
    </ErrorNote>
  );
}
