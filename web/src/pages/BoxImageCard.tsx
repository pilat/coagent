import { Button, Text, TextInput } from "@mantine/core";
import { IconPencil } from "@tabler/icons-react";
import { useState } from "react";
import { C, changeConfiguration, restarting, useConfigurationAct } from "../lib/configuration";
import { Kind } from "../lib/differences";
import { Card } from "../ui/Card";
import { PendingTag } from "../ui/PendingTag";
import { SAVED_NOTE, SidePanelForm } from "../ui/SidePanel";
import { MonoValue } from "../ui/Values";
import css from "./pages.module.css";

export function ImageForm({ onClose }: { onClose: () => void }) {
  const [saved] = useState(C.value?.saved?.defaultBoxImage ?? "");
  const [image, setImage] = useState(saved);
  const value = image.trim();
  const { busy, refusal, run } = useConfigurationAct(
    (revision) => changeConfiguration({ case: "defaultBoxImage", value }, revision),
    onClose,
  );
  return (
    <SidePanelForm
      opened
      onClose={onClose}
      title="Default image"
      submitLabel="Save"
      ready={value !== saved}
      dirty={value !== saved}
      busy={busy}
      error={refusal?.stale || refusal?.general ? refusal.text : ""}
      note={SAVED_NOTE}
      onSubmit={() => void run()}
    >
      <TextInput
        label="Image"
        description="A name Docker on the server can pull or already has. Leave it empty for the one coagent brings."
        error={refusal?.stale || refusal?.general ? undefined : refusal?.text}
        value={image}
        onChange={(e) => setImage(e.currentTarget.value)}
        data-autofocus
      />
      <Text size="xs" c="dimmed">
        Sessions work in it, and runs of pipelines that name no image. Boxes that exist keep their image until you recreate them.
      </Text>
    </SidePanelForm>
  );
}

/** The image in use, and the saved one while it waits for the restart. It does not need Docker. */
export function BoxImageCard({ onChange }: { onChange: () => void }) {
  const saved = C.value?.saved?.defaultBoxImage ?? "";
  if (!saved) return null;
  const used = C.value?.inUse?.defaultBoxImage ?? saved;
  const changed = C.value?.pending.some(({ kind }) => kind === Kind.DEFAULT_BOX_IMAGE);
  return (
    <Card>
      <div className={css.imageLine}>
        <Text span inherit fw={500}>
          Default image
        </Text>
        <MonoValue image copy="Copy image">{used}</MonoValue>
        {changed ? (
          <>
            <MonoValue image>{saved}</MonoValue>
            <PendingTag />
          </>
        ) : null}
        <Button
          variant="default"
          leftSection={<IconPencil size={13} stroke={1.5} />}
          disabled={restarting()}
          onClick={onChange}
        >
          Change…
        </Button>
      </div>
    </Card>
  );
}
