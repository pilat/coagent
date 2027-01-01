import { ReadError } from "../ui/States";
import type { Log } from "./useLog";

/** What could not be read of the conversation; its first read is tried again by itself or at once. */
export function LogError({ log }: { log: Pick<Log, "error" | "loading" | "missing"> & { retry: () => void } }) {
  if (!log.error) return null;
  return (
    <ReadError m={16} mb={0} data-no-anchor onRetry={log.loading || log.missing === false ? log.retry : undefined}>
      {log.error}
    </ReadError>
  );
}
