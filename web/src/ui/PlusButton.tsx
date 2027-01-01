import { Button } from "@mantine/core";
import { IconPlus } from "@tabler/icons-react";

export function PlusButton({ label, onClick, variant }: { label: string; onClick: () => void; variant?: "default" }) {
  return (
    <Button variant={variant} leftSection={<IconPlus size={14} stroke={2} />} onClick={onClick}>
      {label}
    </Button>
  );
}
