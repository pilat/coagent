import { Button, Stack } from "@mantine/core";
import { IconArrowDown } from "@tabler/icons-react";
import { memo, useContext, useEffect, useLayoutEffect, useRef } from "react";
import { selfId } from "../lib/send";
import { Waiting } from "../ui/States";
import { Fold } from "./Fold";
import type { Item } from "./items";
import { LogError } from "./LogError";
import { DayRow, InRow, NewRow, OutRow, YouRow } from "./Rows";
import css from "./run.module.css";
import { RunContext } from "./RunContext";
import { useAddressedCall } from "./useAddressedCall";
import { atEndOf, useFollowEnd } from "./useFollowEnd";
import type { Log } from "./useLog";

// Ask for an earlier page this many pixels before the reader reaches the top.
const NEAR_TOP = 400;
const ABOVE_NEW = 24;

type Props = {
  items: Item[];
  log: Log & { loadEarlier: () => void; retry: () => void };
  working: boolean;
  /** Something else is shown over the conversation, so nothing in it is being read. */
  covered?: boolean;
  onAtEnd: (atEnd: boolean) => void;
};

type BlockProps = {
  item: Item;
  self: string;
  live: boolean;
};

function Block({ item, self, live }: BlockProps) {
  switch (item.k) {
    case "day":
      return <DayRow label={item.label} />;
    case "new":
      return <NewRow />;
    case "you":
      return <YouRow m={item.m} at={item.at} />;
    case "in":
      return <InRow x={item.x} at={item.at} self={self} />;
    case "fold":
      return <Fold rows={item.steps} live={live} />;
    case "row":
      return <OutRow row={item.row} at={item.at} />;
  }
}

// What the run wrote. Other blocks change their key or vanish, as a send does once the daemon shows it.
const isOutput = (item: Item) => item.k === "row" || item.k === "fold";

/** How many blocks of output stand below the one with this key; 0 when it is not drawn. */
export function outputsBelow(items: Item[], key: string): number {
  const at = items.findIndex((item) => item.key === key);
  return at < 0 ? 0 : items.slice(at + 1).filter(isOutput).length;
}

type ViewProps = Omit<Props, "log"> & Props["log"];

// The page is redrawn every second; the props of the log keep their identity until it changes.
const LogView = memo(function LogView({ items, working, covered = false, onAtEnd, loadEarlier, ...log }: ViewProps) {
  const { box, atEnd, onScroll, hold, toEnd } = useFollowEnd(items[0]?.key ?? "", [items, working, log.ended, log.next]);
  const { id } = useContext(RunContext);
  const lastBlock = useRef("");
  const lastRead = useRef("");
  const canLoad = log.earlier && !log.loadingEarlier && !log.loading && !log.error;

  useLayoutEffect(() => {
    const el = box.current;
    const last = items.at(-1);
    // Unconfirmed sends are drawn before the log is read, and must not count as its opening.
    if (!el || !last || log.loading) return;
    const divider = lastBlock.current ? null : el.querySelector("[data-new]");
    if (divider) {
      // Unread output taller than the view opens at its start.
      const above = divider.getBoundingClientRect().top - el.getBoundingClientRect().top - ABOVE_NEW;
      if (above < 0) {
        el.scrollTop += above;
        hold();
      }
    } else if (lastBlock.current && last.key !== lastBlock.current && last.k === "you") {
      toEnd();
    }
    lastBlock.current = last.key;
  }, [items, log.loading]);

  useAddressedCall(box, id, items, hold, canLoad ? loadEarlier : null);

  useEffect(() => {
    const el = box.current;
    const read = !covered && !log.loading && !!el && atEndOf(el);
    if (read) lastRead.current = items.findLast(isOutput)?.key ?? "";
    onAtEnd(read);
  }, [items, atEnd, onAtEnd, log.loading, covered]);

  // A log about as short as the view cannot be scrolled up, so it fills itself.
  useEffect(() => {
    const el = box.current;
    if (el && canLoad && el.scrollHeight <= el.clientHeight + NEAR_TOP) loadEarlier();
  }, [items, canLoad, loadEarlier]);

  const scrolled = () => {
    onScroll();
    if (canLoad && box.current && box.current.scrollTop < NEAR_TOP) loadEarlier();
  };

  const self = selfId();
  const unread = atEnd ? 0 : outputsBelow(items, lastRead.current);
  return (
    <Stack flex={1} mih={0} gap={0} pos="relative">
      <LogError log={log} />
      <div ref={box} className={css.log} onScroll={scrolled} tabIndex={0} role="region" aria-label="Conversation">
        <Stack gap={16} className={css.entries}>
          {log.loading && !log.error ? (
            <div data-no-anchor>
              <Waiting text="Loading the conversation…" />
            </div>
          ) : null}
          {log.earlier ? (
            <Button
              data-no-anchor
              variant="default"
              size="compact-sm"
              mx="auto"
              disabled={log.loadingEarlier}
              onClick={loadEarlier}
            >
              {log.loadingEarlier ? "Loading earlier…" : "Earlier"}
            </Button>
          ) : null}
          {items.map((item) => (
            <Block
              key={item.key}
              item={item}
              self={self}
              live={working && !log.ended && !log.next && item === items.at(-1)}
            />
          ))}
          {working && !log.ended && !log.next ? (
            <Waiting text="Working…" />
          ) : null}
        </Stack>
      </div>
      {atEnd ? null : (
        <Button
          variant={unread ? "filled" : "default"}
          className={css.latest}
          leftSection={<IconArrowDown size={14} stroke={1.5} />}
          onClick={toEnd}
        >
          {unread ? `${unread} new` : "Latest"}
        </Button>
      )}
    </Stack>
  );
});

export function Timeline({ log, ...rest }: Props) {
  return <LogView {...log} {...rest} />;
}
