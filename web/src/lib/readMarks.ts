/* What this browser has shown, kept in its local storage. */

export function lsGet(k: string): string | null {
  try {
    return localStorage.getItem(k);
  } catch {
    return null;
  }
}

export function lsSet(k: string, v: string) {
  try {
    localStorage.setItem(k, v);
  } catch {
    // per-browser convenience only
  }
}

const PREFIX = "coagent.seen";

function hasMarks(): boolean {
  try {
    return Array.from(localStorage, (_, i) => localStorage.key(i))
      .some((key) => key === PREFIX || (key?.startsWith(`${PREFIX}.`) && /^\d+$/.test(key.slice(PREFIX.length + 1))));
  } catch {
    return false;
  }
}

/** False until this browser's very first list of runs: what is on it is old, a run that joins later is news. */
let listedBefore = hasMarks();

export function seenOf(key: string): bigint | null {
  const v = lsGet(`${PREFIX}.${key}`);
  return v ? BigInt(v) : null;
}

export function markSeen(key: string, id: bigint) {
  const cur = seenOf(key);
  if (cur == null || id > cur) lsSet(`${PREFIX}.${key}`, String(id));
}

/** Gives a run its first mark; `newest` is its newest output. */
export function admitRun(key: string, newest: bigint) {
  if (seenOf(key) == null) markSeen(key, listedBefore ? 0n : newest);
}

/** Called after a whole list was admitted, also an empty one. */
export function rememberList() {
  listedBefore = true;
  lsSet(PREFIX, "1");
}
