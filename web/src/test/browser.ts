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

// Setting the hash raises hashchange, as in a browser, but at once.
const hashListeners = new Set<() => void>();
let hash = "";
const testLocation = {
  origin: "http://127.0.0.1:8888",
  pathname: "/",
  search: "",
  get hash() { return hash; },
  set hash(next: string) {
    hash = next;
    hashListeners.forEach((f) => f());
  },
  replace: (next: string) => { testLocation.hash = next; },
};

Object.assign(globalThis, {
  window: globalThis,
  location: testLocation,
  addEventListener: (type: string, f: () => void) => void (type === "hashchange" && hashListeners.add(f)),
  removeEventListener: (type: string, f: () => void) => void (type === "hashchange" && hashListeners.delete(f)),
  history: {
    replaceState: (_state: unknown, _unused: string, url?: string | URL | null) => {
      if (url != null) hash = new URL(String(url), testLocation.origin).hash;
    },
  },
  localStorage: memoryStorage(),
  sessionStorage: memoryStorage(),
});
