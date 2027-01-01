import { create } from "@bufbuild/protobuf";
import { Button, SegmentedControl, Select, Switch, Text, TextInput } from "@mantine/core";
import { IconPlus } from "@tabler/icons-react";
import { useRef } from "react";
import {
  ConnectionTestSchema,
  TestOperator,
  type BlockKind,
  type Connection,
  type ConnectionTest,
  type Pipeline,
  type PipelineProblem,
} from "../gen/coagent/v1/coagent_pb";
import { blockNamed, outcomeOf } from "../lib/pipeline";
import { references } from "../lib/pipelineData";
import { blocksBefore, isWayBack, START } from "../lib/pipelineWays";
import { AddBlock } from "./AddBlock";
import { joinWords, OPERATORS, OUTCOMES } from "./connectionWords";
import css from "./editor.module.css";
import condition from "./condition.module.css";
import { InsertMenu } from "./fields";
import { SettingsPanel } from "./SettingsPanel";

const MOST = 100;

type TestProps = {
  pipeline: Pipeline;
  from: string;
  test: ConnectionTest;
  onSet: (test: ConnectionTest, kind?: string) => void;
};

function TestFields({ pipeline, from, test, onSet }: TestProps) {
  const field = useRef<HTMLInputElement>(null);
  const source = blockNamed(pipeline, from);
  const known = [...(source ? [source] : []), ...blocksBefore(pipeline, from)];
  const looksInside = test.operator === TestOperator.CONTAINS || test.operator === TestOperator.CONTAINS_NOT;
  return (
    <div className={condition.test}>
      <div className={css.withInsert}>
        <TextInput
          ref={field}
          label="Value"
          description="Ask the AI to end with one exact word, then look for that word."
          classNames={{ input: css.script }}
          value={test.value}
          onChange={(e) => onSet({ ...test, value: e.currentTarget.value }, "test value")}
        />
        <InsertMenu
          groups={references(known, pipeline.inputs)}
          onInsert={(value) => {
            onSet({ ...test, value });
            requestAnimationFrame(() => field.current?.focus());
          }}
        />
      </div>
      <div className={condition.compared}>
        <Select
          aria-label="Comparison"
          allowDeselect={false}
          data={OPERATORS.map(({ operator, words }) => ({ value: String(operator), label: words }))}
          value={String(test.operator)}
          onChange={(value) => onSet({ ...test, operator: Number(value) })}
        />
        <TextInput
          aria-label="Text to compare with"
          placeholder="Text"
          error={looksInside && !test.against.trim() ? "Every text contains nothing." : undefined}
          value={test.against}
          onChange={(e) => onSet({ ...test, against: e.currentTarget.value }, "test against")}
        />
      </div>
      <Text size="xs" c="dimmed">
        When no connection of {from} applies, this branch ends, and the run can still succeed.
      </Text>
    </div>
  );
}

type Props = {
  pipeline: Pipeline;
  connection: Connection;
  problems: PipelineProblem[];
  onChange: (change: Partial<Connection>, kind?: string) => void;
  onInsert: (kind: BlockKind) => void;
  onRemove: () => void;
  onClose: () => void;
};

function When({ pipeline, connection, onChange }: Pick<Props, "pipeline" | "connection" | "onChange">) {
  const { from, to, test, limit } = connection;
  const switchTest = (on: boolean) => {
    const first = { value: `{{${from}}}`, operator: TestOperator.CONTAINS };
    onChange({ test: on ? create(ConnectionTestSchema, first) : undefined });
  };
  const setLimit = (typed: string) => {
    const most = Math.min(MOST, Math.max(0, Math.round(Number(typed) || 0)));
    onChange({ limit: most }, "limit");
  };
  const circle = isWayBack(pipeline, connection);
  return (
    <>
      <div>
        <div className={css.fieldLabel}>
          {to} follows when {from} has ended
        </div>
        <SegmentedControl
          fullWidth
          aria-label="Outcome"
          data={OUTCOMES}
          value={String(outcomeOf(connection))}
          onChange={(value) => onChange({ on: Number(value) })}
        />
      </div>
      <div>
        <Switch label="Only if" checked={!!test} onChange={(e) => switchTest(e.currentTarget.checked)} />
        {test ? (
          <TestFields
            pipeline={pipeline}
            from={from}
            test={test}
            onSet={(next, kind) => onChange({ test: next }, kind)}
          />
        ) : null}
      </div>
      <TextInput
        label="At most this many times in one run"
        description={circle ? "Blocks that lead back to each other need a limit on one connection." : undefined}
        placeholder="No limit"
        type="number"
        min={0}
        max={MOST}
        w={220}
        value={limit || ""}
        onChange={(e) => setLimit(e.currentTarget.value)}
      />
    </>
  );
}

export function ConnectionPanel(props: Props) {
  const { pipeline, connection, problems, onInsert, onRemove, onClose } = props;
  const { from, to } = connection;
  const isBack = isWayBack(pipeline, connection);
  const joined = isBack ? "" : joinWords(pipeline, to);
  return (
    <SettingsPanel
      title={from === START ? `Start to ${to}` : `${from} ${isBack ? "back to" : "to"} ${to}`}
      onClose={onClose}
      problems={problems}
      remove={{ label: "Remove connection", onClick: onRemove }}
    >
      {from === START ? null : <When {...props} />}
      {from === START && !joined ? <Text size="sm">{to} begins as soon as the run starts.</Text> : null}
      {joined ? (
        <Text size="xs" c="dimmed">
          {joined}
        </Text>
      ) : null}
      <div>
        <AddBlock place={`Between ${from || "the start"} and ${to}`} onAdd={onInsert}>
          <Button variant="default" leftSection={<IconPlus size={14} stroke={2} />}>
            Insert a block between
          </Button>
        </AddBlock>
      </div>
    </SettingsPanel>
  );
}
