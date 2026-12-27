import { useEffect, useState } from "react";
import type { SlashCommand } from "../gen/coagent/v1/coagent_pb";
import { discovery } from "./client";
import { useReread } from "./useReread";

export type CommandList = { commands: SlashCommand[]; skills: SlashCommand[] };

const EMPTY: CommandList = { commands: [], skills: [] };
const cache = new Map<string, CommandList>();

/** The root's slash commands and skills: cached per root, refetched each time the root is opened and until a read succeeds. */
export function useCommands(sid: bigint): CommandList {
  const key = String(sid);
  const [list, setList] = useState<CommandList>(() => cache.get(key) ?? EMPTY);
  useEffect(() => setList(cache.get(key) ?? EMPTY), [key]);
  useReread(async (signal) => {
    if (sid <= 0n) return false;
    const res = await discovery.listCommands({ sessionId: sid }, { signal });
    if (signal.aborted) return false;
    const next = { commands: res.commands, skills: res.skills };
    cache.set(key, next);
    setList(next);
    return false;
  }, [key, sid]);
  return list;
}

/** The suggestions for what is typed, commands before skills; null while the list should stay closed. */
export function suggest(list: CommandList, value: string): { commands: SlashCommand[]; skills: SlashCommand[] } | null {
  if (!value.startsWith("/") || value.includes("\n")) return null;
  const spaces = value.split(" ").length - 1;
  const skillArg = value.startsWith("/skill ") && spaces === 1;
  if (spaces > 0 && !skillArg) return null;
  const q = value.slice(1).toLowerCase();
  const rank = (c: SlashCommand) => {
    const text = c.text.slice(1).toLowerCase();
    const bare = text.startsWith("skill ") ? text.slice(6) : text;
    if (text.startsWith(q) || bare.startsWith(q)) return 0;
    if (!skillArg && text.includes(q)) return 1;
    return 2;
  };
  const pick = (cs: SlashCommand[]) =>
    cs
      .map((c, i) => ({ c, r: rank(c), i }))
      .filter((x) => x.r < 2)
      .sort((a, b) => a.r - b.r || a.i - b.i)
      .map((x) => x.c);
  const out = { commands: skillArg ? [] : pick(list.commands), skills: pick(list.skills) };
  return out.commands.length + out.skills.length ? out : null;
}
