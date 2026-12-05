import { useState, type FormEvent } from "react";
import { saveToken } from "./lib/token";

export function Gate({ notice }: { notice: string | null }) {
  const [value, setValue] = useState("");
  const t = value.trim();
  const isHash = /^[0-9a-f]{64}$/i.test(t);

  function submit(e: FormEvent) {
    e.preventDefault();
    if (t && !isHash) saveToken(t);
  }

  return (
    <form className="proof-card" onSubmit={submit}>
      <h1>coagent</h1>
      <p className="proof-dim">
        Paste an API token (from <code>coagent token &lt;id&gt;</code>). It stays in this tab&apos;s
        sessionStorage.
      </p>
      {notice && <p className="proof-err">{notice}</p>}
      {isHash && (
        <p className="proof-err">
          That is the <code>token_sha256</code> from the config. Paste the token itself: it starts
          with <code>coagent_</code>.
        </p>
      )}
      <input
        className="proof-input"
        type="password"
        autoComplete="off"
        spellCheck={false}
        placeholder="token"
        value={value}
        onChange={(e) => setValue(e.target.value)}
        autoFocus
      />
      <button className="btn pri" type="submit" disabled={!t || isHash}>
        Connect
      </button>
    </form>
  );
}
