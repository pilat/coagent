import { Anchor, Group, Text } from "@mantine/core";
import { IconBox } from "@tabler/icons-react";
import { useState } from "react";
import { oldImage, type BoxesRead, type ProjectBox } from "../lib/boxes";
import { hrefOf } from "../lib/route";
import { S } from "../lib/store";
import { Card } from "../ui/Card";
import { Details } from "../ui/Values";
import { MonoValue } from "../ui/Values";
import { BoxActions, type AskedBox } from "./BoxActions";
import { BoxDialog } from "./BoxDialog";
import { BoxImage, BoxRefusal, BoxState } from "./BoxFacts";
import { BoxReadNote } from "./BoxReadNote";

/** One box with everything that can be done to it. */
export function BoxCard({ row, read }: { row: ProjectBox; read: BoxesRead }) {
  const [asked, setAsked] = useState<AskedBox | null>(null);
  const { boxes, error } = read;
  const image = boxes?.defaultBoxImage ?? "";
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
              { name: "Image", value: row.box ? <BoxImage row={row} defaultBoxImage={image} /> : null },
              {
                name: "Default image",
                value:
                  image && !row.image && (!row.box || oldImage(row, image)) ? (
                    <Group gap="sm">
                      <MonoValue>{image}</MonoValue>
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
