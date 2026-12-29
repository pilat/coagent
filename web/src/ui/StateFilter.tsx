import { SegmentedControl } from "@mantine/core";
import css from "./ui.module.css";

type Props<Value extends string> = {
  options: { value: Value; label: string; count?: number }[];
  value: Value;
  onChange: (value: Value) => void;
};

export function StateFilter<Value extends string>({ options, value, onChange }: Props<Value>) {
  return (
    <SegmentedControl
      data={options.map((option) => ({
        value: option.value,
        label: (
          <>
            {option.label}{" "}
            {option.count === undefined ? null : <span className={css.filterCount}>{option.count}</span>}
          </>
        ),
      }))}
      value={value}
      onChange={(next) => onChange(next as Value)}
    />
  );
}
