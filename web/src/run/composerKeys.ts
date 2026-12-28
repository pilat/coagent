import type { SlashCommand } from "../gen/coagent/v1/coagent_pb";

export type KeyAction =
  | { kind: "send" }
  | { kind: "accept"; command: SlashCommand }
  | { kind: "highlight"; index: number }
  | { kind: "close" };

type Press = Pick<KeyboardEvent, "key" | "shiftKey" | "isComposing">;

/** What a key does in the message box; null leaves it to the browser. `options` is empty while no list is open. */
export function keyAction(press: Press, text: string, options: SlashCommand[], active: number): KeyAction | null {
  // Enter also ends the composition of a Japanese or Chinese word.
  if (press.isComposing) return null;
  const enter = press.key === "Enter" && !press.shiftKey;
  const command = options[active];
  if (!command) return enter ? { kind: "send" } : null;
  switch (press.key) {
    case "ArrowDown":
      return { kind: "highlight", index: (active + 1) % options.length };
    case "ArrowUp":
      return { kind: "highlight", index: (active - 1 + options.length) % options.length };
    case "Escape":
      return { kind: "close" };
    case "Tab":
      return { kind: "accept", command };
  }
  if (!enter) return null;
  // A command already typed in full is sent instead of being completed to itself.
  const complete = command.text === text.trim() && !command.takesArguments;
  return complete ? { kind: "send" } : { kind: "accept", command };
}
