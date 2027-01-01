import { Anchor, Button, Text } from "@mantine/core";
import { IconCpu, IconPlus } from "@tabler/icons-react";
import { useState } from "react";
import type { ConfiguredModel } from "../gen/coagent/v1/coagent_pb";
import { C, restarting, retryConfiguration, useRowChange } from "../lib/configuration";
import { modelRows } from "../lib/configuredModels";
import { savedProviders } from "../lib/providers";
import { go, hrefOf } from "../lib/route";
import { Card } from "../ui/Card";
import { Page } from "../ui/Page";
import { Empty, Loading } from "../ui/States";
import css from "./pages.module.css";
import { ModelForm } from "./ModelForm";
import { ModelTable } from "./ModelTable";
import { RemoveModel } from "./RemoveModel";

function NoModels({ provider, onAdd }: { provider?: string; onAdd: () => void }) {
  if (!savedProviders().length) {
    return (
      <Empty icon={IconCpu} action={<Button onClick={() => go({ page: "providers" })}>Add a provider</Button>}>
        AI blocks and sessions need a model, and a model needs a provider.
      </Empty>
    );
  }
  return (
    <Empty
      icon={IconCpu}
      action={
        <Button leftSection={<IconPlus size={14} stroke={2} />} disabled={restarting()} onClick={onAdd}>
          Add model
        </Button>
      }
    >
      {provider ? `No models of ${provider} yet.` : "No models yet."}
    </Empty>
  );
}

export function ModelsPage({ provider }: { provider?: string }) {
  const [edited, setEdited] = useState<{ model?: ConfiguredModel } | null>(null);
  const [removed, setRemoved] = useState("");
  const { refused, change, clear, busy } = useRowChange();
  const rows = modelRows().filter(({ model }) => !provider || model.provider === provider);
  const add = () => setEdited({});
  return (
    <Page
      title="Models"
      failed={C.error ? { what: "the models", reason: C.error, onRetry: retryConfiguration } : null}
      description="Models for AI blocks and sessions. Without a choice of their own, they use the default model."
      actions={
        rows.length ? (
          <Button leftSection={<IconPlus size={14} stroke={2} />} disabled={restarting()} onClick={add}>
            Add model
          </Button>
        ) : null
      }
    >
      {C.value ? (
        <Card
          flush
          toolbar={
            provider ? (
              <Text size="sm">
                Models of <b>{provider}</b> · <Anchor href={hrefOf({ page: "models" })} size="sm">Show all</Anchor>
              </Text>
            ) : null
          }
        >
          {rows.length ? (
            <ModelTable
              provider={provider}
              rows={rows}
              busy={busy}
              refused={refused}
              onClear={clear}
              onEdit={(model) => setEdited({ model })}
              onRemove={setRemoved}
              onChange={(id, made) => void change(id, made)}
            />
          ) : (
            <NoModels provider={provider} onAdd={add} />
          )}
        </Card>
      ) : null}
      {!C.value && !C.error ? <Card flush><Loading /></Card> : null}
      {rows.length ? (
        <div className={css.footnote}>
          The context window and the prices are the ones the server read from the providers' catalogs when it started.
        </div>
      ) : null}
      {edited ? <ModelForm model={edited.model} provider={provider} onClose={() => setEdited(null)} /> : null}
      {removed ? <RemoveModel id={removed} onClose={() => setRemoved("")} /> : null}
    </Page>
  );
}
