import { create } from "@bufbuild/protobuf";
import { describe, expect, it } from "vitest";
import {
  InputSender,
  InputState,
  OutputKind,
  OutputRowSchema,
  OutputType,
  SessionInputSchema,
} from "../gen/coagent/v1/coagent_pb";
import type { LocalMsg } from "../lib/store";
import { render } from "../test/render";
import { DayRow, InRow, NewRow, OutRow, YouRow } from "./Rows";
import { RunContext } from "./RunContext";

const send = (extra: Partial<LocalMsg>): LocalMsg => ({
  ikey: "upload",
  text: "",
  at: 0,
  after: "0",
  status: "sending",
  ...extra,
});

it.each([
  { name: "New", row: <NewRow /> },
  { name: "day", row: <DayRow label="Today" /> },
])("keeps the $name line from becoming a scroll anchor", ({ row }) => {
  const html = render(row);
  expect(html.includes('data-no-anchor="true"')).toBe(true);
});

describe("this browser's own send", () => {
  it("names a file as it was picked, then as the daemon stored it", () => {
    const picked = { name: "report?.pdf", size: 12 };
    const draw = (m: LocalMsg) => render(<YouRow m={m} at="" />);
    expect(draw(send({ files: [picked] }))).toContain("report?.pdf · 12 bytes");
    const uploaded = draw(send({ files: [{ ...picked, path: "/input/random/report_.pdf" }] }));
    expect(uploaded).toContain("report_.pdf · 12 bytes");
    expect(uploaded).not.toContain("report?.pdf");
  });

  it("can be retried or discarded only after it failed", () => {
    const failed = render(
      <RunContext value={{ id: "7", subagents: [], live: true }}>
        <YouRow m={send({ status: "failed", error: "no route" })} at="" />
      </RunContext>,
    );
    for (const word of ["not sent", "no route", "Retry", "Discard"]) expect(failed).toContain(word);
    const sending = render(<YouRow m={send({})} at="" />);
    expect(sending).toContain("sending…");
    expect(sending).not.toContain("Retry");
  });
});

it("offers only Discard on an ended run, with the text and error left to copy", () => {
  const html = render(
    <RunContext value={{ id: "7", subagents: [], live: false }}>
      <YouRow m={send({ status: "failed", text: "keep these words", error: "no route" })} at="" />
    </RunContext>,
  );
  for (const word of ["keep these words", "no route", "Discard"]) expect(html).toContain(word);
  expect(html).not.toContain("Retry");
});

describe("another run in the log", () => {
  it("names an input from a run without linking to session zero", () => {
    const input = create(SessionInputSchema, {
      id: 1n,
      text: "work on this block",
      sender: InputSender.SESSION,
      senderSessionId: 0n,
      senderName: "run #42",
      state: InputState.ACCEPTED,
    });
    const html = render(<InRow x={input} at="" self="" />);
    expect(html).toContain("from a run");
    expect(html).not.toContain('href="#/sessions/0"');
    expect(html).not.toContain("<a ");
    expect(html).toContain("work on this block");
  });

  it("links to the project chat that sent an input", () => {
    const input = create(SessionInputSchema, {
      id: 1n,
      text: "go on",
      sender: InputSender.SESSION,
      senderSessionId: 9n,
      senderName: "the project's chat",
      state: InputState.PENDING,
    });
    const asked = render(<InRow x={input} at="" self="" />);
    expect(asked).toContain('href="#/sessions/9"');
    expect(asked).toContain("the project&#x27;s chat");
    expect(asked).toContain("queued");

  });

  it("links to the session named by an old signal", () => {
    const signal = create(OutputRowSchema, {
      type: OutputType.MESSAGE,
      kind: OutputKind.NOTICE,
      signalSessionId: 12n,
      content: "it finished",
    });
    const told = render(<OutRow row={signal} at="" />);
    expect(told).toContain('href="#/sessions/12"');
    expect(told).not.toContain("Daemon");
  });
});

describe("a notice of the daemon", () => {
  const notice = (content: string) =>
    render(<OutRow row={create(OutputRowSchema, { type: OutputType.MESSAGE, kind: OutputKind.NOTICE, content })} at="12:34" />);

  it.each(["❌ LLM error: overloaded", "⚠️ Session error: overloaded"])("is drawn as an error when the run stopped on it: %s", (content) => {
    const html = notice(content);
    expect(html).toContain('role="alert"');
    expect(html).toContain("error: overloaded");
    expect(html).toContain("12:34");
    expect(html).not.toMatch(/❌|⚠|Daemon/);
  });

  it("stands in the text's own size when it only warns", () => {
    const html = notice("⚠️ Context window too small");
    expect(html).not.toContain('role="alert"');
    expect(html).toContain("--mantine-font-size-sm");
    expect(html).not.toMatch(/⚠|Daemon/);
  });
});

describe("the daemon's inputs and outputs", () => {
  it.each([
    { sender: InputSender.HUMAN, senderId: "web", senderName: "", word: "You" },
    { sender: InputSender.HUMAN, senderId: "telegram", senderName: "", word: "You · telegram" },
    { sender: InputSender.APP, senderId: "automation", senderName: "Build app", word: "Build app" },
    { sender: InputSender.SCHEDULE, senderId: "", senderName: "", word: "Schedule" },
  ])("names the input's source: $word", ({ sender, senderId, senderName, word }) => {
    const input = create(SessionInputSchema, { sender, senderId, senderName, text: "**as typed**\nnext line" });
    const html = render(<InRow x={input} at="12:34" self="web" />);
    expect(html).toContain(word);
    expect(html).toContain("**as typed**\nnext line");
    expect(html).not.toContain("<strong>");
    expect(html).toContain("12:34");
  });

  it.each([
    { state: InputState.PENDING, word: "queued for the next step" },
    { state: InputState.REJECTED, word: "rejected" },
    { state: InputState.CANCELLED, word: "cancelled" },
  ])("keeps $word inputs with their command and files", ({ state, word }) => {
    const input = create(SessionInputSchema, {
      state, sender: InputSender.HUMAN, text: "/status", files: [{ path: "/input/report.pdf", sizeBytes: 12n }],
    });
    const html = render(<InRow x={input} at="" self="web" />);
    expect(html).toContain(word);
    expect(html).toMatch(/<code[^>]*>\/status<\/code>/);
    expect(html).toContain("report.pdf · 12 bytes");
  });

  it.each([
    { type: OutputType.SESSION_OPENED, word: "Session started" },
    { type: OutputType.SESSION_REPLACED, word: "Started by /clear of the session before." },
    { type: OutputType.SESSION_CLOSED, word: "Session ended" },
  ])("keeps the lifecycle mark $word", ({ type, word }) => {
    const row = create(OutputRowSchema, { type, content: "details" });
    const html = render(<OutRow row={row} at="12:34" />);
    expect(html).toContain(`${word}: details`);
    expect(html).toContain("12:34");
  });

  it("keeps notices plain, status reports folded and answers as safe Markdown", () => {
    const row = create(OutputRowSchema, { type: OutputType.MESSAGE, kind: OutputKind.NOTICE, content: "**notice**" });
    const notice = render(<OutRow row={row} at="" />);
    expect(notice).toContain("**notice**");
    expect(notice).not.toContain("Daemon:");
    expect(notice).not.toContain("<strong>");
    const report = render(<OutRow row={{ ...row, content: "## Session progress\nprivate figures" }} at="" />);
    expect(report).toContain("Status report");
    expect(report).toContain('aria-expanded="false"');
    expect(report).not.toContain("private figures");
    const answer = render(<OutRow row={{ ...row, kind: OutputKind.ANSWER, content: "**Answer** ![picture](https://example.test/image.png) <script>bad()</script>" }} at="" />);
    expect(answer).toContain("<strong>Answer</strong>");
    expect(answer).toContain('aria-label="Copy the answer"');
    expect(answer).not.toContain("<img");
    expect(answer).not.toContain("<script>");
  });
});
