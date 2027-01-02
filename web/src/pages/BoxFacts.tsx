import { Anchor, Group, Text, Tooltip } from "@mantine/core";
import { boxWork, closeBoxError, type Work } from "../lib/boxWork";
import { boxKey, oldImage, wantedImage, type ProjectBox } from "../lib/boxes";
import { hrefOf } from "../lib/route";
import { clock, useElapsed } from "../ui/Elapsed";
import { RowRefusal } from "../ui/States";
import { StatusBadge } from "../ui/StatusBadge";
import { MonoValue, Tag } from "../ui/Values";

const SLOW = 10;

function WorkBadge({ work }: { work: Work }) {
  return <StatusBadge word={`${work.word} ${clock(useElapsed(work.since))}`} tone="busy" />;
}

/** `known` is false while Docker has never answered. */
export function BoxState({ row, known }: { row: ProjectBox; known: boolean }) {
  const work = boxWork(boxKey(row));
  if (work?.word) return <WorkBadge work={work} />;
  if (!known) return <StatusBadge word="Unknown" tone="idle" />;
  if (!row.box) return <Text size="sm" c="dimmed">No box</Text>;
  return row.box.running ? <StatusBadge word="Running" tone="ok" /> : <StatusBadge word="Stopped" tone="idle" />;
}

function SlowWork({ since, image }: { since: number; image: string }) {
  if (useElapsed(since) < SLOW) return null;
  return (
    <Text size="xs" c="dimmed">
      Docker may be downloading {image}. This can take minutes; you can leave this page, but do not close the tab.
    </Text>
  );
}

const BARE_ID = /^(sha256:)?[0-9a-f]{12,64}$/;

/** Docker names an image by its id once the name belongs to a newer one. */
function ImageName({ image }: { image: string }) {
  if (!BARE_ID.test(image)) return <MonoValue image copy="Copy image">{image}</MonoValue>;
  return (
    <Tooltip label={image}>
      <span>
        <MonoValue>{image.replace("sha256:", "").slice(0, 12)}</MonoValue>
      </span>
    </Tooltip>
  );
}

/** The container's id as `docker ps` prints it. */
export function BoxId({ row }: { row: ProjectBox }) {
  const id = row.box?.containerId;
  if (!id) return null;
  // The row link must sit below the id for its hover target to work.
  return (
    <span style={{ position: "relative", zIndex: 1 }}>
      <MonoValue quiet copy="Copy container ID">{id.slice(0, 12)}</MonoValue>
    </span>
  );
}

/** The image of a box, marked when a box made now would get another one. */
export function BoxImage({ row, defaultBoxImage }: { row: ProjectBox; defaultBoxImage: string }) {
  const work = boxWork(boxKey(row));
  const making = work?.word === "Creating…" || work?.word === "Recreating…";
  if (making && !row.image) return <SlowWork since={work!.since} image={wantedImage(row, defaultBoxImage)} />;
  if (!row.box && !row.image) return null;
  return (
    <Group gap="sm">
      {row.image ? <MonoValue image copy="Copy image">{row.image}</MonoValue> : <ImageName image={row.box?.image || ""} />}
      {row.shared && !row.image ? <Tag>Default</Tag> : null}
      {oldImage(row, defaultBoxImage) ? <Tag>Old image</Tag> : null}
      {making ? <SlowWork since={work!.since} image={wantedImage(row, defaultBoxImage)} /> : null}
    </Group>
  );
}

/** Why the last act on this box was refused, beside the box. */
export function BoxRefusal({ row }: { row: ProjectBox }) {
  const refused = boxWork(boxKey(row))?.error;
  if (!refused) return null;
  return (
    <RowRefusal text={`${refused}. `} onClose={() => closeBoxError(boxKey(row))}>
      <Anchor href={hrefOf({ page: "project", workDir: row.workDir, tab: "sessions" })} size="sm">
        Sessions of {row.name}
      </Anchor>
    </RowRefusal>
  );
}
