import { create } from "@bufbuild/protobuf";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { GetSessionStatusResponseSchema, InputSender, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { S, type Root } from "../lib/store";
import { loadStatus, statusPlace } from "./Status";
import { ThreadPane } from "./ThreadPane";

describe("statusPlace", () => {
  it("gives Status a column only where over 720 px is left for the thread and it", () => {
    for (const width of [1440, 1033]) expect(statusPlace(width, false, true)).toBe("column");
    expect(statusPlace(1032, false, true)).toBe("chip");
    expect(statusPlace(1513, true, true)).toBe("column");
    expect(statusPlace(1512, true, true)).toBe("chip");
  });

  it("collapses the column where it would fit", () => {
    expect(statusPlace(1440, false, false)).toBe("collapsed");
    expect(statusPlace(1513, true, false)).toBe("collapsed");
  });

  it("keeps the narrow window and the phone on the chip, whatever the column's choice", () => {
    for (const width of [1000, 390]) {
      for (const open of [false, true]) expect(statusPlace(width, false, open)).toBe("chip");
    }
  });
});

describe("the open thread", () => {
  const r: Root = {
    id: 1n,
    key: "1",
    name: "",
    project: "p",
    projectDir: "/w",
    title: "t",
    scheduled: false,
    workDir: "/w",
    model: "",
    effort: "",
    status: "active",
    over: true,
    orch: false,
    temp: false,
    worktree: "",
    at: 0,
    state: RuntimeState.IDLE,
    ctx: 0,
    win: 0,
    ask: InputSender.HUMAN,
    askFrom: 0n,
  };
  const html = (place: "column" | "collapsed" | "chip", phone = false) =>
    renderToStaticMarkup(<ThreadPane phone={phone} place={place} />);

  beforeEach(async () => {
    S.roots.set(r.key, r);
    S.open = r.key;
    vi.spyOn(sessions, "getSessionStatus").mockResolvedValue(
      create(GetSessionStatusResponseSchema, {
        sessionId: r.id,
        context: { usedTokens: 124000n, windowTokens: 200000n },
        costUsd: 1.84,
      }),
    );
    await loadStatus(r.key, r.id);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    S.roots.clear();
    S.open = "";
  });

  it("shows the figures in the column and no chip", () => {
    const out = html("column");
    expect(out).toContain('class="stt-col"');
    expect(out).toContain("124k of 200k tokens");
    expect(out).toContain("$1.84");
    expect(out).not.toContain('class="stt-chip"');
  });

  it("keeps the context share and the cost in the header while the column is collapsed", () => {
    const out = html("collapsed");
    expect(out).toContain('class="stt-chip"');
    expect(out).toContain("62%");
    expect(out).toContain("$1.84");
    expect(out).not.toContain('class="stt-col"');
    expect(out).not.toContain('class="stt pop"');
  });

  it("offers the collapsed column even with nothing measured, and the narrow chip only with figures", () => {
    for (const phone of [false, true]) expect(html("chip", phone)).toContain('class="stt-chip"');
    S.open = "2";
    S.roots.set("2", { ...r, id: 2n, key: "2" });
    expect(html("collapsed")).toContain('class="stt-chip"');
    expect(html("column")).toContain("Nothing measured yet.");
    for (const phone of [false, true]) expect(html("chip", phone)).not.toContain('class="stt-chip"');
  });
});
