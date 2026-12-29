import { Box, Button, Spoiler, Stack, Text } from "@mantine/core";
import { memo, useContext, useMemo, useState } from "react";
import type { Subagent } from "../gen/coagent/v1/coagent_pb";
import { handleApiError, sessions } from "../lib/client";
import { ErrorNote, Waiting } from "../ui/States";
import { useRunRead } from "./useRunRead";
import { RunContext } from "./RunContext";
import { Disclosure } from "./Disclosure";
import { FoldView } from "./Fold";
import { Prose } from "./Prose";
import { Answer, DayRow, Said } from "./Rows";
import css from "./run.module.css";
import { buildSubagentItems, withEarlier, withNewest, type Page, type SubagentItem } from "./subagentItems";
import { useAddressedCall } from "./useAddressedCall";
import { useFollowEnd } from "./useFollowEnd";
import { isActive } from "./useSubagents";

const LIMIT = 60;
const COLLAPSED_INPUT = 140;

function useConversation(subagentId: bigint, active: boolean, live: boolean) {
  const [held, setHeld] = useState<Page | null>(null);
  const [loadingEarlier, setLoadingEarlier] = useState(false);
  const [earlierError, setEarlierError] = useState("");
  const readError = useRunRead(
    async (signal) => {
      const page = await sessions.listSubagentMessages({ subagentId, limit: LIMIT }, { signal });
      if (signal.aborted) return false;
      setHeld((now) => withNewest(now, page));
      return active;
    },
    [subagentId, active],
    live,
  );
  const loadEarlier = async () => {
    const before = held?.messages[0]?.id;
    if (!before) return;
    setLoadingEarlier(true);
    setEarlierError("");
    try {
      const page = await sessions.listSubagentMessages({ subagentId, limit: LIMIT, beforeId: before });
      setHeld((now) => withEarlier(now, page, before));
    } catch (err) {
      setEarlierError(handleApiError(err));
    }
    setLoadingEarlier(false);
  };
  return { held, error: readError || earlierError, loadingEarlier, loadEarlier };
}

function Input({ item }: { item: Extract<SubagentItem, { k: "input" }> }) {
  return (
    <Said from={item.from} at={item.at}>
      <Spoiler
        maxHeight={COLLAPSED_INPUT}
        showLabel={item.clipped ? "Show more (clipped by the daemon)" : "Show more"}
        hideLabel="Show less"
      >
        <Text size="sm" className={css.plain}>
          {item.text}
        </Text>
      </Spoiler>
    </Said>
  );
}

const Item = memo(function Item({ item, owner, live }: { item: SubagentItem; owner: bigint; live: boolean }) {
  switch (item.k) {
    case "round":
    case "compaction":
      return (
        <Text size="xs" c="dimmed">
          {item.text}
        </Text>
      );
    case "day":
      return <DayRow label={item.text} />;
    case "input":
      return <Input item={item} />;
    case "summary":
      return (
        <Disclosure label={`Context summary ${item.at}`.trim()}>
          <Prose text={item.text} />
        </Disclosure>
      );
    case "answer":
      return <Answer at={item.at} text={item.text} />;
    case "fold":
      return <FoldView steps={item.steps} owner={owner} live={live} />;
  }
});

type Props = { subagent: Subagent; parent: string };

// The page is redrawn every second; a subagent keeps its identity until it changes.
export const SubagentConversation = memo(function SubagentConversation({ subagent, parent }: Props) {
  const { live } = useContext(RunContext);
  const active = live && isActive(subagent);
  const { held, error, loadingEarlier, loadEarlier } = useConversation(subagent.sessionId, active, live);
  const items = useMemo(() => (held ? buildSubagentItems(held, subagent, parent) : []), [held, subagent, parent]);
  const { box, onScroll, hold } = useFollowEnd(items[0]?.key ?? "", [items]);
  const canLoad = held?.hasMore && !loadingEarlier && !error;
  useAddressedCall(box, String(subagent.sessionId), items, hold, canLoad ? loadEarlier : null);
  return (
    <div ref={box} onScroll={onScroll} className={css.log} tabIndex={0}>
      <Stack gap={16} className={css.entries}>
        {held?.hasMore ? (
          <Button data-no-anchor variant="default" loading={loadingEarlier} onClick={() => void loadEarlier()}>
            Earlier
          </Button>
        ) : null}
        {error ? <ErrorNote data-no-anchor>{error}</ErrorNote> : null}
        {!held && !error ? <Waiting text="Loading the conversation…" /> : null}
        {held && !items.length ? <Text size="sm" c="dimmed">Nothing in its conversation yet.</Text> : null}
        {items.map((item, i) => (
          <Box
            key={item.key}
            data-no-anchor={item.k === "day" || undefined}
            opacity={"compacted" in item && item.compacted ? 0.55 : undefined}
          >
            <Item item={item} owner={subagent.sessionId} live={active && i === items.length - 1} />
          </Box>
        ))}
      </Stack>
    </div>
  );
});
