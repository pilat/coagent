import { CloseButton, TextInput } from "@mantine/core";
import { IconSearch } from "@tabler/icons-react";

type Props = {
  /** Names what is searched, for a screen reader. */
  label: string;
  placeholder: string;
  value: string;
  onChange: (value: string) => void;
};

export function SearchInput({ label, placeholder, value, onChange }: Props) {
  return (
    <TextInput
      w={280}
      aria-label={label}
      placeholder={placeholder}
      leftSection={<IconSearch size={14} stroke={1.5} />}
      rightSection={value ? <CloseButton size="xs" aria-label="Clear the search" onClick={() => onChange("")} /> : null}
      rightSectionPointerEvents="all"
      value={value}
      onChange={(e) => onChange(e.currentTarget.value)}
    />
  );
}
