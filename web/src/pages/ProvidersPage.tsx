import { ActionIcon, Anchor, Button } from "@mantine/core";
import { IconArrowBackUp, IconPencil, IconPlugConnected, IconPlus, IconTrash } from "@tabler/icons-react";
import { useEffect, useRef, useState } from "react";
import type { Provider } from "../gen/coagent/v1/coagent_pb";
import { C, changeConfiguration, restarting, retryConfiguration, useConfigurationAct, useRowChange } from "../lib/configuration";
import { savedModels } from "../lib/configuredModels";
import { Change, count } from "../lib/differences";
import { kindOf, providerRows, type ProviderRow } from "../lib/providers";
import { hrefOf } from "../lib/route";
import { AddCard, Card, CardGrid } from "../ui/Card";
import { ConfirmDialog, DialogList } from "../ui/ConfirmDialog";
import { Page } from "../ui/Page";
import { PendingTag } from "../ui/PendingTag";
import { Loading, RowRefusal } from "../ui/States";
import { Details, LongValue, MonoValue, Tag } from "../ui/Values";
import ui from "../ui/ui.module.css";
import css from "./pages.module.css";
import { TestButton, TestResult, useConnectionTest } from "./ConnectionTest";
import { ProviderForm } from "./ProviderForm";

const modelsOf = (name: string) => savedModels().filter((model) => model.provider === name);

function ProviderDetails({ provider, removed }: { provider: Provider; removed: boolean }) {
  const { name, keySecret, saFile, baseUrl, catalog, keyInFile } = provider;
  const models = modelsOf(name).length;
  return (
    <Details
      rows={[
        {
          name: "Key",
          value: keySecret ? <MonoValue>{keySecret}</MonoValue> : keyInFile && "In config.yaml, not shown",
        },
        { name: "Account file", value: saFile ? <MonoValue>{saFile}</MonoValue> : null },
        {
          name: "Address",
          value: baseUrl && <LongValue>{baseUrl}</LongValue>,
        },
        { name: "Price source", value: catalog },
        {
          name: "Models",
          value: (
            removed ? count(models, "model") : (
              <Anchor href={hrefOf({ page: "models", provider: name })} size="sm">
                {models ? count(models, "model") : "None yet, add a model"}
              </Anchor>
            )
          ),
        },
      ]}
    />
  );
}

type CardProps = { row: ProviderRow; onEdit: () => void; onRemove: () => void };

export function ProviderCard({ row: { provider, change }, onEdit, onRemove }: CardProps) {
  const { name, driver } = provider;
  const { $typeName: _, ...shown } = provider;
  const connection = useConnectionTest({ name, driver }, shown);
  const { refused, change: restore, clear, busy } = useRowChange();
  const button = useRef<HTMLButtonElement>(null);
  const wasBusy = useRef(false);
  useEffect(() => {
    if (wasBusy.current && !busy) button.current?.focus();
    wasBusy.current = busy === name;
  }, [busy, name]);
  const removed = change === Change.REMOVED;
  return (
    <Card
      title={name}
      icon={IconPlugConnected}
      toolbar={<Tag>{kindOf(driver)?.label ?? driver}</Tag>}
      actions={
        removed ? null : (
          <>
            <ActionIcon aria-label={`Edit ${name}`} disabled={restarting()} onClick={onEdit}>
              <IconPencil size={15} stroke={1.5} />
            </ActionIcon>
            <ActionIcon aria-label={`Remove ${name}`} color="red" disabled={restarting()} onClick={onRemove}>
              <IconTrash size={15} stroke={1.5} />
            </ActionIcon>
          </>
        )
      }
      foot={
        removed ? (
          <>
            <Button
              ref={button}
              variant="default"
              leftSection={<IconArrowBackUp size={13} stroke={1.5} />}
              disabled={restarting() || !!busy}
              onClick={() => void restore(name, { case: "restoreProvider", value: name })}
            >
              Keep it
            </Button>
            {refused.text ? <RowRefusal text={refused.text} onClose={clear} /> : null}
          </>
        ) : (
          <>
            <TestButton busy={connection.busy} onClick={() => void connection.test()} />
            <TestResult result={connection.result} />
          </>
        )
      }
    >
      {change ? (
        <div className={css.cardState}>
          <PendingTag change={change} />
        </div>
      ) : null}
      <div className={removed ? ui.stale : undefined}>
        <ProviderDetails provider={provider} removed={removed} />
      </div>
    </Card>
  );
}

/** A key that stands in config.yaml itself goes with the provider; there may be no other copy of it. */
export function removalOf({ name, keySecret, saFile, keyInFile }: Provider) {
  const lost = ["Its address and settings in config.yaml"];
  if (keyInFile) {
    return { lost: [...lost, "Its key, which is written in config.yaml itself"], stays: [], tick: `Remove the key of ${name} for good` };
  }
  if (keySecret) return { lost, stays: [`Its key ${keySecret} in the secrets file on the server`] };
  return { lost, stays: saFile ? [`Its account file ${saFile} on the server`] : [] };
}

function RemoveProvider({ provider, onClose }: { provider: Provider; onClose: () => void }) {
  const { name } = provider;
  const { lost, stays, tick } = removalOf(provider);
  const { busy, refusal, run } = useConfigurationAct(
    (revision) => changeConfiguration({ case: "removeProvider", value: name }, revision),
    onClose,
  );
  const models = modelsOf(name);
  if (models.length) {
    return (
      <ConfirmDialog opened title={`${name} is in use`} onClose={onClose}>
        <div>These models need it. Remove them or give them another provider first.</div>
        <DialogList
          label="Models"
          items={models.map(({ id }) => (
            <Anchor href={hrefOf({ page: "models", provider: name })} size="sm" onClick={onClose}>
              {id}
            </Anchor>
          ))}
        />
      </ConfirmDialog>
    );
  }
  return (
    <ConfirmDialog
      opened
      title={`Remove the provider ${name}?`}
      confirm="Remove provider"
      destructive
      tick={tick}
      busy={busy}
      error={refusal?.text}
      onConfirm={() => void run()}
      onClose={onClose}
    >
      <DialogList label="Lost" strong items={lost} />
      {stays.length ? <DialogList label="Stays" items={stays} /> : null}
      <div>
        {C.value?.inUse?.providers.some((entry) => entry.name === name)
          ? "AI blocks and sessions can use it until the restart."
          : "This provider is not in use yet."}
      </div>
    </ConfirmDialog>
  );
}

export function ProvidersPage() {
  const [edited, setEdited] = useState<{ provider?: Provider } | null>(null);
  const [removed, setRemoved] = useState<Provider | null>(null);
  const rows = providerRows();
  const add = () => setEdited({});
  return (
    <Page
      title="Providers"
      failed={C.error ? { what: "the providers", reason: C.error, onRetry: retryConfiguration } : null}
      description="Services that serve the models. The server talks to them itself; a key never enters a box or this page."
      actions={
        rows.length ? (
          <Button leftSection={<IconPlus size={14} stroke={2} />} disabled={restarting()} onClick={add}>
            Add provider
          </Button>
        ) : null
      }
    >
      {C.value ? (
        <CardGrid>
          {rows.map((row) => (
            <ProviderCard
              key={row.provider.name}
              row={row}
              onEdit={() => setEdited({ provider: row.provider })}
              onRemove={() => setRemoved(row.provider)}
            />
          ))}
          <AddCard
            label="Add provider"
            hint="Anthropic, OpenRouter, OpenAI or a compatible server, Google Vertex AI."
            disabled={restarting()}
            onClick={add}
          />
        </CardGrid>
      ) : null}
      {!C.value && !C.error ? <Card flush><Loading /></Card> : null}
      {edited ? <ProviderForm provider={edited.provider} onClose={() => setEdited(null)} /> : null}
      {removed ? <RemoveProvider provider={removed} onClose={() => setRemoved(null)} /> : null}
    </Page>
  );
}
