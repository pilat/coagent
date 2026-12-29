import { Button, Group, Text } from "@mantine/core";
import { IconDownload, IconFile } from "@tabler/icons-react";
import { useState } from "react";
import type { OutputRow } from "../gen/coagent/v1/coagent_pb";
import { handleApiError } from "../lib/client";
import { downloadFile } from "../lib/download";
import { byteSize } from "../lib/format";
import { ErrorNote } from "../ui/States";
import css from "./run.module.css";
import { Time } from "./Time";

/** `done` counts the bytes read so far and is null while nothing is being read. */
export type DownloadState = {
  done: bigint | null;
  error: string;
};

export const IDLE: DownloadState = { done: null, error: "" };

/** Starts `read` from zero on each call and tells `show` how it goes; a call during a read does nothing. */
export function oneAtATime(
  read: (progress: (done: bigint) => void) => Promise<void>,
  show: (state: DownloadState) => void,
) {
  let running = false;
  return async () => {
    if (running) return;
    running = true;
    show({ done: 0n, error: "" });
    let error = "";
    try {
      await read((done) => show({ done, error: "" }));
    } catch (err) {
      error = handleApiError(err);
    }
    running = false;
    show({ done: null, error });
  };
}

type LineProps = {
  name: string;
  size: bigint;
  at: string;
  state: DownloadState;
  onDownload: () => void;
};

export function FileLine({ name, size, at, state, onDownload }: LineProps) {
  const { done, error } = state;
  return (
    <div>
      <Group gap="sm" className={css.file}>
        <IconFile size={16} stroke={1.5} aria-hidden />
        <Text size="sm" fw={500} className={css.plain}>
          File: {name}
        </Text>
        <Text size="sm" c="dimmed">
          {byteSize(size)}
        </Text>
        <Button
          size="compact-xs"
          variant="default"
          leftSection={<IconDownload size={13} stroke={1.5} />}
          disabled={done !== null}
          onClick={onDownload}
        >
          {done === null ? "Download" : `${byteSize(done)} / ${byteSize(size)}`}
        </Button>
        <Time at={at} />
      </Group>
      {error ? (
        <ErrorNote mt="sm">{error}</ErrorNote>
      ) : null}
    </div>
  );
}

/** A file the run sent. The row is keyed by its output id, so its download never changes file. */
export function FileRow({ row, at, name }: { row: OutputRow; at: string; name: string }) {
  const [state, setState] = useState(IDLE);
  const [start] = useState(() =>
    oneAtATime((progress) => downloadFile(row.sessionId, row.id, name, progress), setState),
  );
  return (
    <FileLine
      name={name}
      size={row.file?.sizeBytes ?? 0n}
      at={at}
      state={state}
      onDownload={() => void start()}
    />
  );
}
