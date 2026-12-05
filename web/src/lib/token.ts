import { useSyncExternalStore } from "react";

const KEY = "coagent.token";

type State = { token: string | null; notice: string | null };

let state: State = { token: read(), notice: null };
const listeners = new Set<() => void>();

function read(): string | null {
  try {
    return sessionStorage.getItem(KEY);
  } catch {
    return null;
  }
}

function set(next: State) {
  state = next;
  listeners.forEach((l) => l());
}

export function getToken(): string | null {
  return state.token;
}

export function saveToken(token: string) {
  try {
    sessionStorage.setItem(KEY, token);
  } catch {
    // The token then lives in memory only and is gone on reload.
  }
  set({ token, notice: null });
}

/** Drops the token and returns the UI to the gate; `notice` is shown there. */
export function forgetToken(notice: string | null = null) {
  try {
    sessionStorage.removeItem(KEY);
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
