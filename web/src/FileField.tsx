import { useRef, useState, type ReactNode } from "react";
import { addFiles, pastedFiles } from "./lib/files";
import { outputSize } from "./thread/Processes";

const PICK_ICON = (
  <svg width="18" height="18" viewBox="0 0 20 20" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true">
    <path transform="rotate(45 10 10)" d="M15.25 6.25v7a4.5 4.5 0 0 1-9 0V4a2.25 2.25 0 0 1 4.5 0v8.75" />
  </svg>
);

/** Wraps a message box: `children` draws the box and puts `pick`, the file button, before its send button. */
export function FileField({ files, onChange, disabled, children }: {
  files: File[];
  onChange: (files: File[]) => void;
  disabled?: boolean;
  children: (pick: ReactNode) => ReactNode;
}) {
  const [error, setError] = useState({ files, text: "" });
  const input = useRef<HTMLInputElement>(null);
  const take = (added: File[]) => {
    if (!added.length) return false;
    const result = addFiles(added);
    const next = [...files, ...result.taken];
    onChange(next);
    setError({ files: next, text: result.error });
    return result.taken.length > 0;
  };
  const pick = (
    <button
      type="button"
      className="file-pick"
      disabled={disabled}
      aria-label="Add files"
      title="Add files"
      onClick={() => input.current?.click()}
    >
      {PICK_ICON}
    </button>
  );
  return (
    <div
      className="file-field"
      onPaste={(e) => {
        if (!disabled && take(pastedFiles(e.clipboardData))) e.preventDefault();
      }}
    >
      {files.length > 0 && (
        <div className="input-files">
          {files.map((f, i) => (
            <span className="file-chip" key={i}>
              <span>{f.name} · {outputSize(BigInt(f.size))}</span>
              <button
                type="button"
                disabled={disabled}
                aria-label={`Remove ${f.name}`}
                onClick={() => onChange(files.filter((_, n) => n !== i))}
              >×</button>
            </span>
          ))}
        </div>
      )}
      {error.files === files && error.text && <p className="cp-err" role="alert">{error.text}</p>}
      {children(pick)}
      <input
        ref={input}
        type="file"
        multiple
        hidden
        disabled={disabled}
        onChange={(e) => {
          take(Array.from(e.target.files ?? []));
          e.target.value = "";
          // The picker leaves focus on the button, where Space and Enter would open it again.
          e.target.parentElement?.querySelector("textarea")?.focus();
        }}
      />
    </div>
  );
}
