import { Button, Group, Modal, Text } from "@mantine/core";

type Props = {
  opened: boolean;
  /** The action in words; also the label of its button. */
  title: string;
  text: string;
  destructive?: boolean;
  onConfirm: () => void;
  onClose: () => void;
};

export function ConfirmDialog({ opened, title, text, destructive, onConfirm, onClose }: Props) {
  return (
    <Modal opened={opened} onClose={onClose} title={title} closeButtonProps={{ "aria-label": "Close" }}>
      <Text size="sm" c="dimmed">
        {text}
      </Text>
      <Group justify="flex-end" gap="sm" mt="lg">
        <Button variant="default" data-autofocus onClick={onClose}>
          Not now
        </Button>
        <Button color={destructive ? "red.8" : undefined} onClick={onConfirm}>
          {title}
        </Button>
      </Group>
    </Modal>
  );
}
