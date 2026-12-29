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

const calls = [];
const cursors = {};
const recordCursor = (name, element, pseudo = null) => {
  cursors[name] = element ? getComputedStyle(element, pseudo).cursor : "missing";
};
const send = window.fetch.bind(window);
window.fetch = async (input, init) => {
  const request = new Request(input, init);
  if (/\/(SetSessionTitle|KillSession)$/.test(request.url)) {
    calls.push({ path: request.url, body: await request.clone().json() });
  }
  if (request.url.endsWith("/CreateSession")) await pause(300);
  return send(input, init);
};

const enter = (field, value) => {
  if (!field) return;
  const prototype = field.tagName === "TEXTAREA" ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  Object.getOwnPropertyDescriptor(prototype, "value").set.call(field, value);
  field.dispatchEvent(new Event("input", { bubbles: true }));
};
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

async function checkInteractions() {
  const checked = {};
  const headButton = document.querySelector("main button[aria-label='Actions on the run']");
  await menu(headButton, "Rename…");
  const name = await until(() => modal()?.querySelector("input"));
  name?.focus();
  name?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  await until(() => !modal() && document.activeElement === headButton);
  checked.escape_keeps_pane = location.hash === "#/runs/7/call/7/x" && visible(document.querySelector(".mantine-Drawer-content"));
  checked.head_focus_returns = document.activeElement === headButton;
  await menu(headButton, "Rename…");
  buttonNamed(modal(), "Save")?.click();
  checked.saved_focus_returns = !!await until(() => !modal() && document.activeElement === headButton);
  await menu(headButton, "Kill…");
  buttonNamed(modal(), "Kill this run")?.click();
  checked.kill_focus_returns = !!await until(() => !modal() && document.activeElement === headButton);

  location.hash = "#/runs";
  const rowOf = (id) => document.querySelector(`main tbody a[href='#/runs/${id}']`)?.closest("tr");
  await until(() => rowOf(8));
  const rowLink = rowOf(7)?.querySelector("a");
  recordCursor("row_link", rowLink);
  recordCursor("row_overlay", rowLink, "::after");
  recordCursor("sort_title", document.querySelector("main th button"));
  const search = document.querySelector("input[aria-label='Search by name, number or project']");
  enter(search, "Other run");
  const clear = await until(() => document.querySelector("button[aria-label='Clear the search']"));
  const clearRect = clear?.getBoundingClientRect();
  const hit = clearRect && document.elementFromPoint(clearRect.x + clearRect.width / 2, clearRect.y + clearRect.height / 2);
  checked.search_clear_hit = !!hit && hit.closest("button") === clear;
  checked.search_clear_pointer = !!hit && getComputedStyle(hit).cursor === "pointer";
  hit?.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 1 }));
  checked.search_cleared = !!await until(() => search?.value === "" && rowOf(7));
  enter(search, "");
  await until(() => rowOf(7));
  const rowButton = (id) => rowOf(id)?.querySelector("button[aria-label='Actions on the run']");
  const firstButton = rowButton(7);
  const rect = firstButton?.getBoundingClientRect();
  checked.row_button_above_link = !!rect && document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2)?.closest("button") === firstButton;
  const model = rowOf(7)?.querySelector('[title="vendor/model"]');
  const modelRect = model?.getBoundingClientRect();
  checked.model_title_above_link = !!modelRect && document.elementFromPoint(modelRect.x + modelRect.width / 2, modelRect.y + modelRect.height / 2)?.closest("[title]") === model;
  await menu(firstButton, "Rename…");
  enter(modal()?.querySelector("input"), "Unsent name");
  await pause(50);
  const closingRename = modal();
  const renameHeight = closingRename?.getBoundingClientRect().height;
  buttonNamed(closingRename, "Cancel")?.click();
  await pause(0);
  checked.rename_keeps_fade = closingRename?.querySelector("input")?.value === "Unsent name" &&
    Math.abs(closingRename.getBoundingClientRect().height - renameHeight) < 1;
  await until(() => !modal());
  const secondButton = rowButton(8);
  await menu(secondButton, "Rename…");
  checked.rename_is_fresh = modal()?.querySelector("input")?.value === "Other run";
  const savedRename = modal();
  buttonNamed(savedRename, "Save")?.click();
  checked.row_focus_returns = !!await until(() => !modal() && document.activeElement === secondButton);
  checked.rename_exit_unmounted = !!await until(() => savedRename && !savedRename.isConnected);
  checked.rename_targets_row = calls.some(({ path, body }) => path.endsWith("/SetSessionTitle") && body.sessionId === "8" && body.title === "Other run");
  const beforeKill = calls.length;
  await menu(rowButton(7), "Kill…");
  const sort = [...document.querySelectorAll("main th button")].find((b) => b.textContent === "Run");
  sort?.click();
  enter(document.querySelector("input[aria-label='Search by name, number or project']"), "Other run");
  await until(() => !rowOf(7));
  checked.counts_follow_search = document.querySelector("main label[data-active] span span")?.textContent === "1";
  checked.question_keeps_name = modal()?.textContent.includes("“Check”") === true;
  buttonNamed(modal(), "Kill this run")?.click();
  await until(() => !modal());
  checked.kill_targets_hidden_row = calls.slice(beforeKill).some(({ path, body }) => path.endsWith("/KillSession") && body.sessionId === "7");
  enter(document.querySelector("input[aria-label='Search by name, number or project']"), "");
  await until(() => rowOf(7));

  location.hash = "#/projects";
  const newRun = await until(() => document.querySelector("button[aria-label='New run in shop']"));
  newRun?.click();
  const form = await until(() => [...document.querySelectorAll(".mantine-Drawer-content")].find(visible));
  checked.row_presets_project = form?.querySelector("input.mantine-Select-input")?.value.includes("/work/shop") === true;
  const task = form?.querySelector("textarea");
  enter(task, "keep this row draft");
  await pause(50);
  buttonNamed(form, "Start")?.click();
  await until(() => buttonNamed(form, "Cancel")?.disabled);
  form?.querySelector("button[aria-label=Close]")?.click();
  task?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  document.querySelector(".mantine-Drawer-overlay")?.click();
  checked.busy_form_stays = visible(form) && buttonNamed(form, "Cancel")?.disabled === true;
  await until(() => form?.querySelector("[role=alert]"));
  buttonNamed(form, "Cancel")?.click();
  await until(() => !visible(form));
  document.querySelector("button[aria-label='New run in notes']")?.click();
  const next = await until(() => [...document.querySelectorAll(".mantine-Drawer-content")].find(visible));
  checked.new_project_keeps_draft = next?.querySelector("textarea")?.value === "keep this row draft";
  checked.new_project_clears_refusal = !next?.querySelector("[role=alert]") && next?.querySelector("input.mantine-Select-input")?.value.includes("/work/notes") === true;
  buttonNamed(next, "Cancel")?.click();
  await until(() => !visible(next));
  const projectAddress = `#/projects/${encodeURIComponent("/work/100% #проект")}`;
  for (const tab of ["runs", "pipeline", "environment"]) {
    const address = projectAddress + (tab === "runs" ? "" : `/${tab}`);
    const label = tab[0].toUpperCase() + tab.slice(1);
    location.hash = address;
    await until(() => document.querySelector("main h1")?.textContent === "Encoded folder");
    location.hash = "#/runs/7";
    await until(() => document.querySelector("main h1")?.textContent === "Check");
    history.back();
    checked[`back_to_${tab}`] = !!await until(() => location.hash === address &&
      document.querySelector("main h1")?.textContent === "Encoded folder" &&
      document.querySelector("main [role=tab][aria-selected=true]")?.textContent === label &&
      document.querySelector("main code")?.textContent === "/work/100% #проект");
  }
  const brand = document.querySelector(".mantine-AppShell-header a[aria-label='coagent, home']");
  brand?.focus();
  const brandStyle = brand && getComputedStyle(brand);
  checked.brand_focus_ring = document.activeElement === brand && brandStyle?.outlineStyle === "solid" &&
    parseFloat(brandStyle.outlineWidth) > 0 && brandStyle.cursor === "pointer" && brandStyle.textDecorationLine === "none";
  return checked;
}

const PAGES = {
  "#/projects": "Projects",
  "#/projects/%2Fwork%2Fshop": "shop",
  "#/projects/%2Fwork%2Fshop/pipeline": "shop",
  "#/projects/%2Fwork%2Fshop/environment": "shop",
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
  recordCursor("shell_menu", document.querySelector(".mantine-AppShell-navbar a[href='#/projects']"));
  recordCursor("disabled_control", dialog?.querySelector("button[type=submit]:disabled"));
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
    cursors,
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
  report.interactions = await checkInteractions();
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
