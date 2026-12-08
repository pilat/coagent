import { useState, type ReactNode } from "react";
import { addFiles, pastedFiles } from "./lib/files";
import { outputSize } from "./thread/Processes";

export function FileField({ files, onChange, disabled, children }: {
  files: File[];
  onChange: (files: File[]) => void;
  disabled?: boolean;
  children: ReactNode;
}) {
  const [error, setError] = useState({ files, text: "" });
  const take = (added: File[]) => {
    if (!added.length) return false;
    const result = addFiles(added);
    const next = [...files, ...result.taken];
    onChange(next);
    setError({ files: next, text: result.error });
    return result.taken.length > 0;
  };
  return (
    <div
      className="file-field"
      onPaste={(e) => {
        if (!disabled && take(pastedFiles(e.clipboardData))) e.preventDefault();
      }}
    >
      <div className="input-files">
        <label className="file-pick">
          Add files
          <input
            type="file"
            multiple
            disabled={disabled}
            onChange={(e) => {
              take(Array.from(e.target.files ?? []));
              e.target.value = "";
            }}
          />
        </label>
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
      {error.files === files && error.text && <p className="cp-err" role="alert">{error.text}</p>}
      {children}
    </div>
  );
}
