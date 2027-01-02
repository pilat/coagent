import { Anchor, Group, Text } from "@mantine/core";
import { IconBox } from "@tabler/icons-react";
import { useState } from "react";
import { oldImage, type BoxesRead, type ProjectBox } from "../lib/boxes";
import { pipelinesKnown } from "../lib/pipelines";
import { hrefOf } from "../lib/route";
import { S } from "../lib/store";
import type { PipelinesRead } from "../lib/usePipelines";
import { Card } from "../ui/Card";
import { Details } from "../ui/Values";
import { MonoValue } from "../ui/Values";
import { BoxActions, type AskedBox } from "./BoxActions";
import { BoxDialog } from "./BoxDialog";
import { BoxId, BoxImage, BoxRefusal, BoxState } from "./BoxFacts";
import { BoxReadNote } from "./BoxReadNote";
import { BoxUse } from "./BoxUse";

/** One box with everything that can be done to it. */
export function BoxCard({ row, read, pipelineRead }: { row: ProjectBox; read: BoxesRead; pipelineRead?: PipelinesRead }) {
  const [asked, setAsked] = useState<AskedBox | null>(null);
  const { boxes, error } = read;
  const image = boxes?.defaultBoxImage ?? "";
  const known = pipelineRead?.known(row.workDir) ?? pipelinesKnown(row.workDir);
  return (
    <Card
      title={row.image ? `Box for ${row.image}` : "Box"}
      icon={IconBox}
      actions={boxes ? <BoxActions wide row={row} defaultBoxImage={image} stale={!!error} onAsk={setAsked} /> : null}
    >
      <Group gap="md" align="stretch" style={{ flexDirection: "column" }}>
        {error && !row.image ? <BoxReadNote read={read} /> : null}
        <BoxRefusal row={row} />
        {boxes || error ? (
          <Details
            rows={[
              { name: "State", value: <BoxState row={row} known={!!boxes} /> },
              { name: "Container", value: row.box ? <BoxId row={row} /> : null },
              { name: "Used by", value: known ? <BoxUse row={row} read={pipelineRead} /> : null },
              { name: "Image", value: row.box ? <BoxImage row={row} defaultBoxImage={image} /> : null },
              {
                name: "Default image",
                value:
                  image && !row.image && (!row.box || oldImage(row, image)) ? (
                    <Group gap="sm">
                      <MonoValue image>{image}</MonoValue>
                      <Anchor href={hrefOf({ page: "environments" })} size="sm">
                        Change
                      </Anchor>
                    </Group>
                  ) : null,
              },
            ]}
          />
        ) : !S.error ? (
          <Text size="sm" c="dimmed">
            Loading…
          </Text>
        ) : null}
      </Group>
      {asked ? <BoxDialog asked={asked} defaultBoxImage={image} readError={error} onClose={() => setAsked(null)} /> : null}
    </Card>
  );
}
