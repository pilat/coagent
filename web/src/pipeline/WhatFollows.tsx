import { create } from "@bufbuild/protobuf";
import { SegmentedControl, Select, UnstyledButton } from "@mantine/core";
import { IconChevronRight } from "@tabler/icons-react";
import { useState } from "react";
import {
  ConnectionOutcome,
  ConnectionTestSchema,
  TestOperator,
  type BlockKind,
  type Pipeline,
} from "../gen/coagent/v1/coagent_pb";
import { connectionId, kindName, outcomeOf } from "../lib/pipeline";
import { otherwise, type Asked } from "../lib/pipelineEdits";
import { canConnect, START } from "../lib/pipelineWays";
import { connectionWords, OUTCOMES } from "./connectionWords";
import css from "./editor.module.css";
import { KINDS } from "./kinds";

const ONLY_IF = "if";

const CHOICES = [...OUTCOMES, { value: ONLY_IF, label: "Only if" }];

const NEW = "new:";

type Props = {
  pipeline: Pipeline;
  from: string;
  onOpen: (connection: string) => void;
  onAddBlock: (kind: BlockKind, asked: Asked) => void;
  onConnect: (to: string, asked: Asked) => void;
};

export function WhatFollows({ pipeline, from, onOpen, onAddBlock, onConnect }: Props) {
  const next = otherwise(pipeline, from);
  const suggested = next.test ? ONLY_IF : String(outcomeOf(next));
  const [chosen, setChosen] = useState("");
  const choice = chosen || suggested;
  const own = pipeline.connections.filter((connection) => connection.from === from);
  const others = pipeline.blocks.map(({ name }) => name).filter((name) => canConnect(pipeline, from, name));

  const asked = (): Asked => {
    if (choice !== ONLY_IF) return { on: Number(choice), test: undefined };
    if (next.test) return next;
    const test = create(ConnectionTestSchema, { value: `{{${from}}}`, operator: TestOperator.CONTAINS });
    return { on: ConnectionOutcome.SUCCESS, test };
  };
  const add = (value: string | null) => {
    if (!value) return;
    setChosen("");
    if (value.startsWith(NEW)) onAddBlock(Number(value.slice(NEW.length)), asked());
    else onConnect(value, asked());
  };

  return (
    <section>
      <h3 className={css.sectionTitle}>What follows</h3>
      {own.length ? (
        <ul className={css.follows}>
          {own.map((connection) => (
            <li key={connection.to}>
              <UnstyledButton className={css.follow} onClick={() => onOpen(connectionId(connection))}>
                <span className={css.followName}>{connection.to}</span>
                <span className={css.followWords}>{from === START ? "With the run" : connectionWords(connection)}</span>
                <IconChevronRight size={14} stroke={1.8} aria-hidden />
              </UnstyledButton>
            </li>
          ))}
        </ul>
      ) : null}
      {from === START ? null : (
        <SegmentedControl
          fullWidth
          mb={8}
          aria-label="When the next one follows"
          data={CHOICES}
          value={choice}
          onChange={setChosen}
        />
      )}
      <Select
        aria-label="Add what follows"
        placeholder="Add a block or a connection…"
        value={null}
        data={[
          {
            group: "New block",
            items: KINDS.map(({ kind }) => ({ value: `${NEW}${kind}`, label: kindName(kind) })),
          },
          { group: "Block of this pipeline", items: others },
        ]}
        onChange={add}
      />
    </section>
  );
}
