// Runs before the client so its policy violations and API calls are observed.
const blocked = [];
document.addEventListener("securitypolicyviolation", (e) => blocked.push(`${e.effectiveDirective} ${e.blockedURI}`));
localStorage.setItem("coagent.token", "probe");

const visible = (el) => !!el && el.getBoundingClientRect().height > 0;
const pause = (ms) => new Promise((done) => setTimeout(done, ms));
const until = async (find) => {
  const deadline = performance.now() + 10_000;
  while (performance.now() < deadline) {
    const found = find();
    if (found) return found;
    await pause(50);
  }
  throw new Error(`Timed out after 10s waiting for ${find}`);
};

const calls = [];
let pipelineReads = 0;
let scopedPipelineReadGate = null;
let loseStartReply = false;
let failSessionRead = "";
const cursors = {};
const report = { blocked, cursors, interactions: {}, pages: {}, titles: {}, step: "loading" };
const recordCursor = (name, element) => {
  cursors[name] = element ? getComputedStyle(element).cursor : "missing";
};
const send = window.fetch.bind(window);
window.fetch = async (input, init) => {
  const request = new Request(input, init);
  if (/\/(SetSessionTitle|KillSession|CreateSession|ChangeConfiguration|ListProviderModels|SavePipeline|RemovePipeline|StartRun|RunAgain|StopRun|StopSession|GetRun|GetBlockOutput)$/.test(request.url)) {
    calls.push({ path: request.url, body: await request.clone().json() });
  }
  if (request.url.endsWith("/StreamSessionEvents")) return eventStream();
  if (request.url.endsWith("/ListOutput")) {
    const { sessionId, afterId } = await request.clone().json();
    if (sessionId === "297") {
      if (failSessionRead) {
        const message = failSessionRead === "internal" ? "Conversation read failed" : "Conversation read interrupted";
        return Response.json({ code: failSessionRead, message }, { status: 500 });
      }
      return Response.json({ rows: [] });
    }
    if (sessionId === "298") {
      return Response.json({ code: "failed_precondition", message: "No such session" }, { status: 400 });
    }
    if (["41", "42", "43", "44", "45"].includes(sessionId)) {
      return Response.json({ rows: afterId ? [] : [{
        id: "50", sessionId, type: "OUTPUT_TYPE_MESSAGE", kind: "OUTPUT_KIND_ANSWER",
        createdAt: "2026-12-29T02:05:00Z", content: `Fix wrote an answer in session ${sessionId}.`,
      }] });
    }
  }
  if (request.url.endsWith("/GetSessionStatus") && new URLSearchParams(location.search).get("probe") === "pipeline-runs") {
    return Response.json({ costUsd: 1.15, promptTokens: "12345", cacheReadTokens: "1234", completionTokens: "123" });
  }
  if (request.url.endsWith("/StopSession")) return Response.json({});
  if (request.url.endsWith("/SetSessionTitle") && (await request.clone().json()).title === "Pending rename") {
    await pause(500);
    return Response.json({ code: "unavailable", message: "Rename refused" }, { status: 503 });
  }
  if (/\/(CreateSession|KillSession|SavePipeline)$/.test(request.url)) await pause(300);
  const answer = await send(input, init);
  if (loseStartReply && request.url.endsWith("/StartRun") && answer.ok) {
    loseStartReply = false;
    return Response.json({ code: "unavailable", message: "Start reply lost" }, { status: 503 });
  }
  if (request.url.endsWith("/ListPipelines")) {
    const gate = scopedPipelineReadGate;
    if (gate && (await request.clone().json()).workDir === gate.folder) {
      gate.waiting++;
      await gate.promise;
      gate.delivered++;
    }
    pipelineReads++;
  }
  if (!changedRun || !request.url.endsWith("/ListSessions")) return answer;
  const { sessions } = await answer.json();
  return Response.json({ sessions: sessions.map((run) => (run.id === changedRun.id ? { ...run, ...changedRun } : run)) });
};

// The daemon's event stream, whose hints make the client read the runs again.
let changedRun = null;
let events;
const event = (value) => {
  const body = new TextEncoder().encode(JSON.stringify(value));
  const head = new Uint8Array(5);
  new DataView(head.buffer).setUint32(1, body.length);
  events.enqueue(new Uint8Array([...head, ...body]));
};
function eventStream() {
  const body = new ReadableStream({
    start(controller) {
      events = controller;
      event({});
    },
  });
  return new Response(body, { headers: { "Content-Type": "application/connect+json" } });
}

const input = async (command) => {
  const done = await send("/probe-pointer", { method: "POST", body: JSON.stringify(command) });
  if (!done.ok) throw new Error(await done.text());
};
const pointAt = (element, click = false) => {
  const { x, y, width, height } = element.getBoundingClientRect();
  return input({ x: x + width / 2, y: y + height / 2, click });
};

const enter = (field, value) => {
  if (!field) return;
  const prototype = field.tagName === "TEXTAREA" ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(prototype, "value").set.call(field, value);
  field.dispatchEvent(new Event("input", { bubbles: true }));
};

async function checkProjectPicker(dialog, task) {
  const project = dialog.querySelector("input.mantine-Select-input");
  const start = dialog.querySelector("button[type=submit]");
  const creates = () => calls.filter(({ path }) => path.endsWith("/CreateSession")).length;
  const before = creates();
  for (const [name, text] of [["notes", "notes"], ["missing", "no such project"]]) {
    report.step = `editing Project to ${text}`;
    project.focus();
    project.select();
    await input({ text: "shop" });
    await until(() => [...document.querySelectorAll("[role=option]")].some((option) =>
      visible(option) && option.textContent === "shop · /work/shop"));
    await input({ key: "ArrowDown" });
    await input({ enter: true });
    await until(() => project.value === "shop · /work/shop");
    await pause(1100);
    report.interactions.project_pick_survives_redraw = project.value === "shop · /work/shop";
    task.focus();
    task.select();
    await input({ text: "keep me" });
    await until(() => !start.disabled);
    project.focus();
    await input({ key: "Escape" });
    await input({ enter: true });
    report.interactions.project_enter_closed = creates() === before;
    project.select();
    await input({ text });
    await input({ enter: true });
    report.interactions[`project_edit_${name}`] = start.disabled && creates() === before && project.value === text;
    project.blur();
    await until(() => project.value === "");
  }
  project.focus();
}
const buttonNamed = (parent, name) => [...(parent?.querySelectorAll("button") ?? [])].find((b) => b.textContent === name);
const modal = () => [...document.querySelectorAll(".mantine-Modal-content")].find((element) => {
  const overlay = element.closest(".mantine-Modal-root")?.querySelector(".mantine-Modal-overlay");
  // Closing content keeps its height while fading; its overlay already stops accepting input.
  return visible(element) && overlay && getComputedStyle(overlay).pointerEvents !== "none";
});
const menu = async (button, name) => {
  button?.click();
  const item = await until(() => {
    const id = button?.getAttribute("aria-controls");
    const dropdown = id && document.getElementById(id);
    return [...(dropdown?.querySelectorAll("[role=menuitem]") ?? [])].find((el) => el.textContent === name);
  });
  item?.click();
  return until(modal);
};

const clickAt = (x, y) => {
  const hit = document.elementFromPoint(x, y);
  hit?.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 1 }));
  return hit;
};

window.addEventListener("load", async () => {
  try {
    if (new URLSearchParams(location.search).get("probe") === "pipeline-runs") await checkPipelineRuns();
    else await checkPage();
  } catch (error) {
    report.error = error.stack ?? String(error);
  }
  await send("/probe-report", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(report),
  });
});
