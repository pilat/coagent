import { useEffect, useRef, useState } from "react";
import { FileField } from "../FileField";
import type { SlashCommand } from "../gen/coagent/v1/coagent_pb";
import { suggest, useCommands } from "../lib/commands";
import { sendLocal } from "../lib/send";
import type { Root } from "../lib/store";

export function Composer({ r, sid, newest, live, disabled }: { r: Root; sid: bigint; newest: bigint; live: boolean; disabled: boolean }) {
  const [v, setV] = useState("");
  const [files, setFiles] = useState<File[]>([]);
  const [active, setActive] = useState(0);
  const [dismissed, setDismissed] = useState<string | null>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const listRef = useRef<HTMLDivElement>(null);
  const list = useCommands(live ? sid : 0n);

  const groups = disabled || dismissed === v ? null : suggest(list, v);
  const flat = groups ? [...groups.commands, ...groups.skills] : [];
  const cur = flat.length ? Math.min(active, flat.length - 1) : -1;

  useEffect(() => setActive(0), [v]);
  useEffect(() => {
    listRef.current?.querySelector<HTMLElement>(`[data-i="${cur}"]`)?.scrollIntoView({ block: "nearest" });
  }, [cur]);

  const send = () => {
    const t = v.trim();
    if ((!t && !files.length) || disabled) return;
    setV("");
    setFiles([]);
    void sendLocal(r.key, sid, t, newest, files);
  };
  const accept = (c: SlashCommand) => {
    const next = c.text + (c.takesArguments ? " " : "");
    const after = suggest(list, next);
    setV(next);
    // "/skill " keeps the list open on the skills; anything else closes it.
    setDismissed(after && after.commands.length + after.skills.length > 1 ? null : next);
    field.current?.focus();
  };

  const option = (c: SlashCommand, i: number) => (
    <div
      key={c.text}
      id={`cmd-${i}`}
      data-i={i}
      role="option"
      aria-selected={i === cur}
      className={"sg-o" + (i === cur ? " on" : "")}
      onMouseDown={(e) => e.preventDefault()}
      onMouseMove={() => i !== cur && setActive(i)}
      onClick={() => accept(c)}
    >
      <span className="sg-n">
        <b>{c.text}</b>
        {c.argumentHint && <i>{c.argumentHint}</i>}
      </span>
      {c.description && <span className="sg-d">{c.description}</span>}
    </div>
  );

  return (
    <form
      className="cp"
      onSubmit={(e) => {
        e.preventDefault();
        send();
      }}
    >
      {groups && (
        <div className="sg" id="cmd-list" role="listbox" aria-label="Commands" ref={listRef}>
          {groups.commands.length > 0 && <div className="sg-h">Commands</div>}
          {groups.commands.map((c, i) => option(c, i))}
          {groups.skills.length > 0 && <div className="sg-h">Skills</div>}
          {groups.skills.map((c, i) => option(c, groups.commands.length + i))}
        </div>
      )}
      <FileField files={files} onChange={setFiles} disabled={disabled}>
        {(pick) => (
          <div className="cp-box solo">
            <textarea
              ref={field}
              rows={1}
              value={v}
              disabled={disabled}
              placeholder={disabled ? "This session has ended" : "Message…"}
              aria-label="Message"
              role="combobox"
              aria-autocomplete="list"
              aria-expanded={!!groups}
              aria-controls="cmd-list"
              aria-activedescendant={cur >= 0 ? `cmd-${cur}` : undefined}
              onChange={(e) => {
                setV(e.target.value);
                setDismissed(null);
              }}
              onKeyDown={(e) => {
                if (cur >= 0) {
                  const c = flat[cur];
                  if (e.key === "ArrowDown" || e.key === "ArrowUp") {
                    e.preventDefault();
                    const d = e.key === "ArrowDown" ? 1 : -1;
                    setActive((cur + d + flat.length) % flat.length);
                    return;
                  }
                  if (e.key === "Escape") {
                    e.preventDefault();
                    setDismissed(v);
                    return;
                  }
                  // A command already typed in full sends on Enter instead of re-accepting itself.
                  const typed = c.text === v.trim() && !c.takesArguments;
                  if (e.key === "Tab" || (e.key === "Enter" && !e.shiftKey && !typed)) {
                    e.preventDefault();
                    accept(c);
                    return;
                  }
                }
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  send();
                }
              }}
            />
            {pick}
            <button className="send" type="submit" disabled={(!v.trim() && !files.length) || disabled}>
              Send
            </button>
          </div>
        )}
      </FileField>
    </form>
  );
}
