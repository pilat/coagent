// The client's modules read the URL and web storage at load; Node has neither.
function memoryStorage() {
  const m = new Map<string, string>();
  return {
    get length() { return m.size; },
    key: (i: number) => [...m.keys()][i] ?? null,
    getItem: (k: string) => m.get(k) ?? null,
    setItem: (k: string, v: string) => void m.set(k, String(v)),
    removeItem: (k: string) => void m.delete(k),
    clear: () => m.clear(),
  };
}

Object.assign(globalThis, {
  window: globalThis,
  location: { origin: "http://127.0.0.1:8888", pathname: "/", search: "", hash: "" },
  history: { replaceState: () => {} },
  localStorage: memoryStorage(),
  sessionStorage: memoryStorage(),
});
