// Runs before the client: signs it in, opens the New run dialog and writes what the browser did into the page.
const blocked = [];
document.addEventListener("securitypolicyviolation", (e) => blocked.push(`${e.effectiveDirective} ${e.blockedURI}`));
localStorage.setItem("coagent.token", "probe");

const visible = (el) => !!el && el.getBoundingClientRect().height > 0;
const pause = (ms) => new Promise((done) => setTimeout(done, ms));
const until = async (find) => {
  for (let i = 0; i < 60; i++) {
    const found = find();
    if (found) return found;
    await pause(50);
  }
  return null;
};

const PAGES = {
  "#/projects": "Projects",
  "#/projects/%2Fwork%2Fshop": "shop",
  "#/runs": "Runs",
  "#/runs/7": "Check",
  "#/pipelines": "Pipelines",
  "#/environments": "Environments",
  "#/secrets": "Secrets",
};

window.addEventListener("load", async () => {
  const button = await until(() => [...document.querySelectorAll("button")].find((b) => b.textContent === "New run"));
  button?.click();
  const dialog = await until(() => [...document.querySelectorAll("[role=dialog]")].find(visible));
  const task = dialog?.querySelector("textarea");
  if (task) {
    // React reads a change only when the value is set past its own setter.
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(task, "keep me");
    task.dispatchEvent(new Event("input", { bubbles: true }));
    await pause(100);
    dialog.querySelector("button[type=submit]").click();
  }
  const refusal = await until(() => dialog?.querySelector("[role=alert]"));
  const shown = visible(dialog);
  const refused = visible(refusal);
  const kept = task?.value ?? "";
  const navbar = document.querySelector(".mantine-AppShell-navbar");
  const main = document.querySelector(".mantine-AppShell-main");
  const report = {
    blocked,
    inline_ran: window.inlineRan === true,
    navbar_width: navbar?.getBoundingClientRect().width ?? 0,
    main_padding: main ? parseFloat(getComputedStyle(main).paddingLeft) : 0,
    dialog_shown: shown,
    refusal_shown: refused,
    kept_text: kept,
    log_scrolls: false,
    log_fits: false,
    place_moved: 10000,
    images: 0,
    conversation_fits: false,
    fonts: [],
  };
  location.hash = "#/runs/7";
  const table = await until(() => document.querySelector(".mantine-AppShell-main .tw"));
  await pause(200);
  const log = document.querySelector("[role=region][aria-label=Conversation]");
  const message = document.querySelector("textarea[aria-label=Message]");
  const page = document.documentElement;
  if (table) {
    report.log_scrolls = log.scrollHeight > log.clientHeight && log.getBoundingClientRect().bottom <= innerHeight;
    report.log_fits = log.scrollWidth <= log.clientWidth && table.scrollWidth > table.clientWidth;
  }
  if (table) {
    // Virtual time can reach the pane before Chromium delivers its scroll event.
    await new Promise((done) => {
      log.addEventListener("scroll", done, { once: true });
      log.scrollTop = log.scrollHeight / 2;
    });
    await pause(200);
    const top = log.getBoundingClientRect().top;
    const block = [...log.querySelectorAll("p, pre, table")].find((b) => b.getBoundingClientRect().bottom > top);
    const before = block.getBoundingClientRect().top;
    const width = log.clientWidth;
    let resized = false;
    const observer = new ResizeObserver((entries) => {
      if (entries.some((entry) => entry.contentRect.width < width)) {
        requestAnimationFrame(() => { resized = true; });
      }
    });
    observer.observe(log);
    location.hash = "#/runs/7/call/7/x";
    // Reading the width can precede resize callbacks. Measure in the frame after their delivery.
    await until(() => resized);
    observer.disconnect();
    await pause(400);
    if (resized && log.clientWidth < width) report.place_moved = Math.abs(block.getBoundingClientRect().top - before);
  }
  await document.fonts.ready;
  report.fonts = [...new Set(
    [...document.fonts]
      .filter((font) => font.status === "loaded")
      .map((font) => font.family.replace(/["']/g, "")),
  )];
  report.images = document.images.length;
  report.conversation_fits =
    visible(message) &&
    message.getBoundingClientRect().bottom <= innerHeight &&
    page.scrollHeight <= innerHeight &&
    page.scrollWidth <= innerWidth;
  report.pages = {};
  for (const [address, heading] of Object.entries(PAGES)) {
    location.hash = address;
    await until(() => document.querySelector("main h1")?.textContent === heading);
    await pause(200);
    report.pages[address] = document.querySelector("main").innerText;
  }
  const out = document.createElement("pre");
  out.id = "probe";
  out.textContent = JSON.stringify(report);
  document.body.append(out);
});
