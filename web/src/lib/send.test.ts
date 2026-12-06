import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { beforeEach, describe, expect, it } from "vitest";
import { InputSender, SessionInputSchema } from "../gen/coagent/v1/coagent_pb";
import { matchLocal } from "./send";
import type { LocalMsg } from "./store";

const T0 = Date.UTC(2026, 0, 5, 10);
const MIN = 60_000;

const input = (id: bigint, text: string, at: number, sender = InputSender.HUMAN, senderId = "web") =>
  create(SessionInputSchema, { id, text, receivedAt: timestampFromMs(at), sender, senderId });

const sent = (ikey: string, text: string, at: number): LocalMsg => ({ ikey, text, at, after: "0", status: "sent" });

const ids = (m: Map<string, { id: bigint }>) => Object.fromEntries([...m].map(([k, x]) => [k, x.id]));

beforeEach(() => {
  localStorage.clear();
});

describe("matchLocal", () => {
  it("pairs a send with a human input of the same text", () => {
    const got = matchLocal([input(7n, "other", T0), input(8n, "hi", T0)], [sent("a", "hi", T0)]);
    expect(ids(got)).toEqual({ a: 8n });
  });

  it("accepts an input received up to five minutes before the send, not earlier", () => {
    expect(ids(matchLocal([input(7n, "hi", T0 - 4 * MIN)], [sent("a", "hi", T0)]))).toEqual({ a: 7n });
    expect(ids(matchLocal([input(7n, "hi", T0 - 6 * MIN)], [sent("a", "hi", T0)]))).toEqual({});
  });

  it("matches the oldest send first and uses each input once", () => {
    const mine = [sent("late", "ok", T0 + MIN), sent("early", "ok", T0)];
    expect(ids(matchLocal([input(7n, "ok", T0), input(8n, "ok", T0 + MIN)], mine))).toEqual({ early: 7n, late: 8n });
    expect(ids(matchLocal([input(7n, "ok", T0)], mine))).toEqual({ early: 7n });
  });

  it("ignores input from a coordinator, an app or a schedule", () => {
    const inputs = [InputSender.SESSION, InputSender.APP, InputSender.SCHEDULE].map((s, i) => input(BigInt(i), "hi", T0, s));
    expect(ids(matchLocal(inputs, [sent("a", "hi", T0)]))).toEqual({});
  });

  it("once this client's id is known, ignores the same text from another client", () => {
    const inputs = [input(7n, "hi", T0, InputSender.HUMAN, "telegram"), input(8n, "hi", T0, InputSender.HUMAN, "web")];
    expect(ids(matchLocal(inputs, [sent("a", "hi", T0)]))).toEqual({ a: 7n });
    localStorage.setItem("coagent.self", "web");
    expect(ids(matchLocal(inputs, [sent("a", "hi", T0)]))).toEqual({ a: 8n });
  });
});
