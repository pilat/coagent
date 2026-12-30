import { ActionIcon, Anchor, Group, Menu, Text, Tooltip } from "@mantine/core";
import { IconAlertTriangle, IconArrowBackUp, IconDots, IconPencil, IconStar, IconTrash } from "@tabler/icons-react";
import { useEffect, useRef, type ReactNode } from "react";
import type { ConfiguredModel } from "../gen/coagent/v1/coagent_pb";
import { C, restarting, type Change as Made } from "../lib/configuration";
import { savedModels, type ModelRow } from "../lib/configuredModels";
import { Change } from "../lib/differences";
import { modelName } from "../lib/models";
import { hrefOf } from "../lib/route";
import { DataTable } from "../ui/DataTable";
import { PendingTag } from "../ui/PendingTag";
import { RowRefusal } from "../ui/States";
import ui from "../ui/ui.module.css";
import { MonoValue, Tag } from "../ui/Values";
import { staleText } from "./ModelForm";
import css from "./pages.module.css";

const tokens = (n: bigint) => (n >= 1_000_000n ? `${Number(n) / 1e6}M` : `${Math.round(Number(n) / 1000)}k`);
const dollars = (n: number) => `$${n.toFixed(2)}`;

type RowActs = {
  onEdit: (model: ConfiguredModel) => void;
  onRemove: (id: string) => void;
  onChange: (id: string, change: Made) => void;
  busy: string;
};

function ModelIdentity({ row, onEdit }: { row: ModelRow } & Pick<RowActs, "onEdit">) {
  const { model, known, change, isDefault, becomesDefault } = row;
  const name = modelName(model.id);
  return (
    <>
      <Group gap="sm">
        {change === Change.REMOVED ? (
          <span className={css.gone}>{name}</span>
        ) : (
          <Anchor component="button" type="button" className={ui.opensRow} c="var(--ui-text)" fw={500} size="sm" onClick={() => onEdit(model)}>
            {name}
          </Anchor>
        )}
        {isDefault ? <Tag icon={IconStar}>Default</Tag> : null}
        {becomesDefault ? <PendingTag>Default after the restart</PendingTag> : null}
        {change ? <PendingTag change={change} /> : null}
        {known?.catalogStale ? (
          <Tooltip label={staleText(model.provider)} multiline w={300}>
            <span title="">
              <Tag warning icon={IconAlertTriangle}>Not in the catalog</Tag>
            </span>
          </Tooltip>
        ) : null}
      </Group>
      {name === model.id ? null : <MonoValue quiet copy={`Copy the id of ${name}`}>{model.id}</MonoValue>}
    </>
  );
}

function ModelMenu({ row: { model, change }, onEdit, onRemove, onChange, busy }: { row: ModelRow } & RowActs) {
  const { id } = model;
  const button = useRef<HTMLButtonElement>(null);
  const wasBusy = useRef(false);
  useEffect(() => {
    if (wasBusy.current && !busy) button.current?.focus();
    wasBusy.current = busy === id;
  }, [busy, id]);
  const only = savedModels().length === 1;
  const isSavedDefault = id === C.value?.saved?.defaultModel;
  return (
    <Menu position="bottom-end">
      <Menu.Target>
        <ActionIcon ref={button} aria-label={`Actions on ${modelName(id)}`} disabled={restarting() || !!busy}>
          <IconDots size={16} stroke={1.5} />
        </ActionIcon>
      </Menu.Target>
      <Menu.Dropdown>
        {change === Change.REMOVED ? (
          <Menu.Item
            leftSection={<IconArrowBackUp size={14} stroke={1.5} />}
            onClick={() => onChange(id, { case: "restoreModel", value: id })}
          >
            Keep it
          </Menu.Item>
        ) : (
          <>
            {isSavedDefault ? null : (
              <Menu.Item
                leftSection={<IconStar size={14} stroke={1.5} />}
                onClick={() => onChange(id, { case: "defaultModel", value: id })}
              >
                Make default
              </Menu.Item>
            )}
            <Menu.Item leftSection={<IconPencil size={14} stroke={1.5} />} onClick={() => onEdit(model)}>
              Edit…
            </Menu.Item>
            <Menu.Item
              color="red"
              leftSection={<IconTrash size={14} stroke={1.5} />}
              disabled={only}
              onClick={() => onRemove(id)}
            >
              Remove…
              {only ? <span className={css.menuHint}>Runs need at least one model</span> : null}
            </Menu.Item>
          </>
        )}
      </Menu.Dropdown>
    </Menu>
  );
}

/** A figure of the catalog; the server learns those of a new model when it starts. */
function Fact({ row, children }: { row: ModelRow; children: ReactNode }) {
  if (children) return children;
  return (
    <Text span inherit c="dimmed" title={row.known ? undefined : "Known after the restart"}>
      –
    </Text>
  );
}

type TableProps = RowActs & { rows: ModelRow[]; refused: { key: string; text: string }; onClear: () => void };

export function ModelTable({ rows, refused, onClear, ...acts }: TableProps) {
  return (
    <DataTable<ModelRow>
      rows={rows}
      rowKey={({ model }) => model.id}
      rowNote={({ model }) => (refused.key === model.id ? <RowRefusal text={refused.text} onClose={onClear} /> : null)}
      minWidth={920}
      columns={[
        { title: "Model", width: "40%", cell: (row) => <ModelIdentity row={row} onEdit={acts.onEdit} /> },
        {
          title: "Provider",
          width: "14%",
          cell: ({ model }) => <Anchor href={hrefOf({ page: "providers" })} size="sm">{model.provider}</Anchor>,
        },
        {
          title: "Tags",
          cell: ({ model }) => (
            <Group gap={6}>
              {model.tags.map((tag) => (
                <Tag key={tag}>{tag}</Tag>
              ))}
            </Group>
          ),
        },
        {
          title: "Context",
          right: true,
          width: 90,
          cell: (row) => <Fact row={row}>{row.known?.contextWindow ? tokens(row.known.contextWindow) : null}</Fact>,
        },
        {
          title: "Price, 1M in / out",
          right: true,
          width: 160,
          cell: (row) => (
            <Fact row={row}>
              {row.known?.inputPrice || row.known?.outputPrice
                ? `${dollars(row.known.inputPrice)} / ${dollars(row.known.outputPrice)}`
                : null}
            </Fact>
          ),
        },
        { title: "", right: true, width: 60, cell: (row) => <ModelMenu row={row} {...acts} /> },
      ]}
    />
  );
}
