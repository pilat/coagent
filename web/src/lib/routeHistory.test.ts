import { expect, it, vi } from "vitest";
import type { Route } from "./route";

const PIPELINE: Route = { page: "pipeline", workDir: "/work/shop", id: "7" };
const PIPELINE_HASH = "#/projects/%2Fwork%2Fshop/pipelines/7";

type Entry = { hash: string; state: Record<string, unknown> | null };

/** A tab's history as a browser keeps it: what one asks for happens at once, its events and `back` happen later. */
async function tab() {
  vi.resetModules();
  const listeners = new Set<() => void>();
  const entries: Entry[] = [{ hash: "#/projects", state: null }];
  const tasks: (() => void)[] = [];
  let at = 0;
  const settle = () => {
    for (let task = tasks.shift(); task; task = tasks.shift()) task();
  };
  const changedFrom = (hash: string) => {
    if (hash !== entries[at].hash) tasks.push(() => listeners.forEach((listener) => listener()));
  };
  const put = (entry: Entry, isNew: boolean) => {
    if (isNew) at++;
    entries.splice(at, isNew ? entries.length : 1, entry);
  };
  const open = (hash: string, isNew: boolean) => {
    const before = entries[at].hash;
    // A link to the present address replaces the entry, which loses its state without any hashchange.
    put({ hash, state: null }, isNew && hash !== before);
    changedFrom(before);
  };
  const traverse = (delta: number) =>
    tasks.push(() => {
      if (!entries[at + delta]) return;
      const before = entries[at].hash;
      at += delta;
      changedFrom(before);
    });
  Object.assign(globalThis, {
    location: {
      get hash() {
        return entries[at].hash;
      },
      set hash(hash: string) {
        if (hash !== entries[at].hash) open(hash, true);
      },
      replace: (hash: string) => open(hash, false),
    },
    history: {
      get state() {
        return entries[at].state;
      },
      pushState: (state: Entry["state"], _unused: string, hash: string) => put({ hash, state }, true),
      replaceState: (state: Entry["state"], _unused: string, hash = entries[at].hash) => put({ hash, state }, false),
      back: () => traverse(-1),
      go: traverse,
    },
    addEventListener: (type: string, listener: () => void) => void (type === "hashchange" && listeners.add(listener)),
    requestAnimationFrame: (draw: () => void) => draw(),
    scrollTo: vi.fn(),
  });
  const routing = await import("./route");
  const { keepPlaces } = await import("./place");
  keepPlaces();
  const page = () => {
    const { page } = routing.currentRoute();
    expect(location.hash).toBe(routing.hrefOf(routing.currentRoute()));
    return page;
  };
  const step = (act: () => void) => () => {
    act();
    settle();
    return page();
  };
  return {
    ...routing,
    page,
    click: (hash: string) => step(() => open(hash, true))(),
    back: step(() => history.back()),
    forward: step(() => history.go(1)),
    act: (work: () => void) => step(work)(),
  };
}

/** The pipeline with unsaved changes, opened from Runs, which was opened from Projects. */
async function held(before: (client: Awaited<ReturnType<typeof tab>>) => void = () => {}) {
  const client = await tab();
  client.click("#/runs");
  before(client);
  client.click(PIPELINE_HASH);
  const asked = vi.fn();
  const release = client.holdRoute(asked);
  const leave = () => {
    release();
    return client.act(asked.mock.calls.at(-1)![1]);
  };
  return { ...client, asked, release, leave };
}

it("asks once for each Back that is stayed on, and then still navigates", async () => {
  const { asked, back, click, release } = await held();
  for (const times of [1, 2]) {
    expect(back()).toBe("pipeline");
    expect(asked).toHaveBeenCalledTimes(times);
    expect(asked.mock.calls.at(-1)![0]).toEqual({ page: "runs" });
  }
  release();
  expect(click("#/secrets")).toBe("secrets");
  expect(back()).toBe("pipeline");
  expect(back()).toBe("runs");
  expect(back()).toBe("projects");
  expect(asked).toHaveBeenCalledTimes(2);
});

it("leaves to where Back went, once and after a second Back over the open question", async () => {
  for (const times of [1, 2]) {
    const { asked, back, forward, click, leave } = await held();
    for (let i = 0; i < times; i++) back();
    expect(leave()).toBe("runs");
    expect(asked).toHaveBeenCalledTimes(times);
    expect(forward()).toBe("pipeline");
    expect(back()).toBe("runs");
    expect(back()).toBe("projects");
    expect(click("#/secrets")).toBe("secrets");
  }
});

it("asks once for a menu link; staying keeps every earlier page behind Back", async () => {
  const { asked, back, click } = await held();
  expect(click("#/secrets")).toBe("pipeline");
  expect(asked).toHaveBeenCalledExactlyOnceWith({ page: "secrets" }, expect.any(Function));
  // The cancelled link leaves a second entry of this page, which the first Back leaves in silence.
  expect(back()).toBe("pipeline");
  expect(asked).toHaveBeenCalledOnce();
  expect(back()).toBe("pipeline");
  expect(asked.mock.calls.at(-1)![0]).toEqual({ page: "runs" });
});

it("leaves by a menu link and comes back to the pipeline", async () => {
  const { asked, back, click, leave } = await held();
  click("#/secrets");
  expect(leave()).toBe("secrets");
  expect(asked).toHaveBeenCalledOnce();
  expect(back()).toBe("pipeline");
  expect(click("#/providers")).toBe("providers");
});

it.each(["back", "link"])(
  "keeps address and page together when the present page's link was clicked before: %s",
  async (way) => {
    const { asked, back, click, leave } = await held(({ click }) => {
      click("#/runs");
      click("#/runs");
    });
    click(PIPELINE_HASH);
    const go = () => (way === "back" ? back() : click("#/secrets"));
    expect(go()).toBe("pipeline");
    expect(asked).toHaveBeenCalledOnce();
    expect(leave()).toBe(way === "back" ? "runs" : "secrets");
    expect(asked).toHaveBeenCalledOnce();
    expect(click("#/providers")).toBe("providers");
    expect(back()).toBe(way === "back" ? "runs" : "secrets");
  },
);

it("goes back over a message's anchor, which becomes an entry of its run", async () => {
  const { asked, back, leave, currentRoute } = await held(({ click }) => {
    click("#/runs/12");
    expect(click("#part")).toBe("run");
  });
  expect(back()).toBe("pipeline");
  expect(asked).toHaveBeenCalledOnce();
  expect(leave()).toBe("run");
  expect(currentRoute()).toMatchObject({ id: "12" });
  expect(back()).toBe("run");
  expect(back()).toBe("runs");
});

it("asks before the client itself goes, without touching the address", async () => {
  const { act, asked, back, go, leave } = await held();
  expect(act(() => go({ page: "secrets" }))).toBe("pipeline");
  expect(asked).toHaveBeenCalledOnce();
  expect(leave()).toBe("secrets");
  expect(back()).toBe("pipeline");
  expect(back()).toBe("runs");
});

it("asks before Forward too, and stays", async () => {
  const { asked, back, forward, leave, holdRoute } = await held();
  back();
  leave();
  const release = holdRoute(asked);
  expect(forward()).toBe("runs");
  expect(asked.mock.calls.at(-1)![0]).toEqual(PIPELINE);
  release();
  expect(back()).toBe("pipeline");
});

it("puts a stored pipeline in the place of its draft, so Back opens no second draft", async () => {
  const { act, back, click, replaceRoute } = await tab();
  click("#/projects/%2Fwork%2Fshop/pipelines");
  click("#/projects/%2Fwork%2Fshop/pipelines/new");
  expect(act(() => replaceRoute(PIPELINE))).toBe("pipeline");
  expect(location.hash).toBe(PIPELINE_HASH);
  expect(back()).toBe("project");
  expect(back()).toBe("projects");
});
