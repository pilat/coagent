import { Anchor, Group, Text } from "@mantine/core";
import { IconBox } from "@tabler/icons-react";
import { useState } from "react";
import type { BoxesRead } from "../lib/boxes";
import { hrefOf } from "../lib/route";
import { S } from "../lib/store";
import { Card } from "../ui/Card";
import { Details } from "../ui/Values";
import { MonoValue } from "../ui/Values";
import { BoxActions, type AskedBox } from "./BoxActions";
import { BoxDialog } from "./BoxDialog";
import { BoxImage, BoxRefusal, BoxState } from "./BoxFacts";
import { BoxReadNote } from "./BoxReadNote";

/** One project's box with everything that can be done to it. */
export function BoxCard({ workDir, name, read }: { workDir: string; name: string; read: BoxesRead }) {
  const [asked, setAsked] = useState<AskedBox | null>(null);
  const { boxes, error } = read;
  const row = { workDir, name, box: boxes?.boxes.find((box) => box.workDir === workDir) };
  const image = boxes?.newBoxImage ?? "";
  return (
    <Card
      title="Box"
      icon={IconBox}
      actions={boxes ? <BoxActions wide row={row} newBoxImage={image} stale={!!error} onAsk={setAsked} /> : null}
    >
      <Group gap="md" align="stretch" style={{ flexDirection: "column" }}>
        {error ? <BoxReadNote read={read} /> : null}
        <BoxRefusal row={row} />
        {boxes || error ? (
          <Details
            rows={[
              { name: "State", value: <BoxState row={row} known={!!boxes} /> },
              { name: "Image", value: row.box ? <BoxImage row={row} newBoxImage={image} /> : null },
              {
                name: "New boxes use",
                value:
                  image && (!row.box || row.box.image !== image) ? (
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
      {asked ? <BoxDialog asked={asked} newBoxImage={image} readError={error} onClose={() => setAsked(null)} /> : null}
    </Card>
  );
}
