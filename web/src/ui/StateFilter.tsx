import { SegmentedControl } from "@mantine/core";
import css from "./ui.module.css";
import { Count } from "./Values";

type Option<Value extends string> = {
  value: Value;
  label: string;
  count?: number;
  /** Its count waits for the operator, as the menu's does. */
  attention?: boolean;
};

type Props<Value extends string> = {
  options: Option<Value>[];
  value: Value;
  onChange: (value: Value) => void;
};

function OptionCount({ count, attention }: { count?: number; attention?: boolean }) {
  if (count === undefined) return null;
  if (attention && count) {
    return (
      <span className={css.filterPill}>
        <Count>{count}</Count>
      </span>
    );
  }
  return <span className={css.filterCount}>{count}</span>;
}

export function StateFilter<Value extends string>({ options, value, onChange }: Props<Value>) {
  return (
    <SegmentedControl
      data={options.map((option) => ({
        value: option.value,
        label: (
          <>
            {option.label}{" "}
            <OptionCount {...option} />
          </>
        ),
      }))}
      value={value}
      onChange={(next) => onChange(next as Value)}
    />
  );
}
