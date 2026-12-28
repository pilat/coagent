import { useSyncExternalStore } from "react";

const KEY = "coagent.token";

type State = { token: string | null; notice: string | null };

let state: State = { token: adoptFragment() ?? read(), notice: null };
const listeners = new Set<() => void>();

// `coagent web` prints the page with `#token=`; adopt it before store.ts reads the hash.
function adoptFragment(): string | null {
  const m = window.location.hash.match(/^#token=([A-Za-z0-9_-]+)$/);
  if (!m) return null;
  persist(m[1]);
  try {
    history.replaceState(null, "", window.location.pathname + window.location.search);
  } catch {
    // a refusing frame keeps the hash; the token is still adopted
  }
  return m[1];
}

function read(): string | null {
  try {
    return localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

function persist(token: string) {
  try {
    localStorage.setItem(KEY, token);
  } catch {
    // The token then lives in memory only and is gone on reload.
  }
}

function set(next: State) {
  state = next;
  listeners.forEach((l) => l());
}

export function getToken(): string | null {
  return state.token;
}

export function adoptTokenFragment(): boolean {
  if (state.token) return false;
  const token = adoptFragment();
  if (!token) return false;
  set({ token, notice: null });
  return true;
}

export function saveToken(token: string) {
  persist(token);
  set({ token, notice: null });
}

/** Drops the token and returns the UI to the gate; `notice` is shown there. */
export function forgetToken(notice: string | null = null) {
  try {
    localStorage.removeItem(KEY);
  } catch {
    // nothing stored
  }
  set({ token: null, notice });
}

export function useAuth(): State {
  return useSyncExternalStore(
    (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
    () => state,
  );
}
