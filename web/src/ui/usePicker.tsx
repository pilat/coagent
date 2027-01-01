import { Select } from "@mantine/core";
import { useState } from "react";

type Props = {
  label: string;
  data: { value: string; label: string }[];
  focus?: boolean;
  onEdit?: () => void;
};

/** Search text can change without Select changing its stored option. */
export function usePicker({ label, data, focus, onEdit }: Props) {
  const [picked, pick] = useState<string | null>(null);
  const [search, setSearch] = useState("");
  const selected = data.find((option) => option.value === picked);
  const value = selected?.label === search ? selected.value : "";
  const select = (next: string | null, label = "") => {
    pick(next);
    setSearch(label);
  };
  return {
    value,
    picked,
    select,
    field: (
      <Select
        label={label}
        placeholder={`Choose a ${label.toLowerCase()}`}
        searchable
        data-autofocus={focus || undefined}
        data={data}
        value={picked}
        searchValue={search}
        onChange={(next) => {
          onEdit?.();
          select(next, data.find((option) => option.value === next)?.label);
        }}
        onSearchChange={(next) => {
          if (next !== search) onEdit?.();
          setSearch(next);
        }}
        onBlur={() => {
          if (!value) select(null);
        }}
        onKeyDown={(event) => {
          if (event.key === "Enter") event.preventDefault();
        }}
      />
    ),
  };
}
