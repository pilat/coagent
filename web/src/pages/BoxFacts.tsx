import { Anchor, Group, Text, Tooltip } from "@mantine/core";
import { boxWork, closeBoxError, type Work } from "../lib/boxWork";
import type { ProjectBox } from "../lib/boxes";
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
  const work = boxWork(row.workDir);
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
  if (!BARE_ID.test(image)) return <MonoValue copy="Copy image">{image}</MonoValue>;
  return (
    <Tooltip label={image}>
      <span>
        <MonoValue>{image.replace("sha256:", "").slice(0, 12)}</MonoValue>
      </span>
    </Tooltip>
  );
}

/** The image of a box, marked when new boxes are made from another one. */
export function BoxImage({ row, newBoxImage }: { row: ProjectBox; newBoxImage: string }) {
  const work = boxWork(row.workDir);
  if (work?.word && !work.word.startsWith("Removing")) return <SlowWork since={work.since} image={newBoxImage} />;
  if (!row.box) return null;
  return (
    <Group gap="sm">
      <ImageName image={row.box.image} />
      {row.box.image === newBoxImage ? null : <Tag>Old image</Tag>}
    </Group>
  );
}

/** Why the last act on this box was refused, beside the box. */
export function BoxRefusal({ row }: { row: ProjectBox }) {
  const refused = boxWork(row.workDir)?.error;
  if (!refused) return null;
  return (
    <RowRefusal text={`${refused}. `} onClose={() => closeBoxError(row.workDir)}>
      <Anchor href={hrefOf({ page: "project", workDir: row.workDir, tab: "runs" })} size="sm">
        Runs of {row.name}
      </Anchor>
    </RowRefusal>
  );
}
