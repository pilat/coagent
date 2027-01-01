import { OutputType, type OutputPreview } from "../gen/coagent/v1/coagent_pb";

export const LIFE_LINE: Partial<Record<OutputType, string>> = {
  [OutputType.SESSION_OPENED]: "Session started",
  [OutputType.SESSION_CLOSED]: "Session ended",
  [OutputType.SESSION_REPLACED]: "Started by /clear of the session before.",
};

/** How the daemon's /status reply starts. */
export const STATUS_HEAD = /^(## Session progress|📊 \*\*Session Status\*\*)/;

/** An explicit stop, unlike a budget park, is no unread answer. */
export const STOP_HEAD = "⏸️ Session stopped";

/** First readable line of a message, markdown marks stripped. */
export function firstLine(x?: { type: OutputType; content: string }): string {
  if (!x) return "";
  const life = LIFE_LINE[x.type];
  if (life) return life;
  if (STATUS_HEAD.test(x.content.trimStart())) return "Status report";
  const line =
    x.content
      .split("\n")
      .map((l) => l.trim())
      .find((l) => l && !l.startsWith("```") && !/^\|?[-:| ]+\|?$/.test(l)) ?? "";
  return line
    .replace(/^#+\s*|^[-*>]\s+|^\[.\]\s*/g, "")
    .replace(/[`*]/g, "")
    .replace(/(?<![\p{L}\p{N}_])(_+)([^\s_](?:.*?[^\s_])?)\1(?![\p{L}\p{N}_])/gu, "$2");
}
export const previewLine = (p?: OutputPreview) => (p ? firstLine({ type: p.type, content: p.preview }) : "");
