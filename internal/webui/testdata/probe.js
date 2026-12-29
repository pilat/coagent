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
const cursors = {};
const report = { blocked, cursors, interactions: {}, pages: {}, step: "loading" };
const recordCursor = (name, element) => {
  cursors[name] = element ? getComputedStyle(element).cursor : "missing";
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

const clickAt = (x, y) => {
  const hit = document.elementFromPoint(x, y);
  hit?.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, detail: 1 }));
  return hit;
};

async function checkRowCovers(page) {
  report.step = `${page} row covers`;
  const checked = report.interactions;
  const address = location.hash;
  const rows = () => [...document.querySelectorAll("main tbody tr")];
  const ready = () => document.querySelector("main h1")?.textContent.toLowerCase() === page && rows().length > 0;
  await until(() => ready() && ![...document.querySelectorAll(".mantine-Drawer-content")].some(visible));
  checked[`${page}_covers_cell_bound`] = rows().every((row) => {
    const href = row.querySelector("a:not([aria-hidden=true])")?.getAttribute("href");
    return [...row.cells].every((cell) => {
      const covers = cell.querySelectorAll(":scope > a[aria-hidden=true]");
      const hidden = getComputedStyle(cell).display === "none";
      const contained = covers[0]?.offsetParent === cell || (hidden && covers[0]?.offsetParent === null);
      return covers.length === 1 && contained && getComputedStyle(cell).position === "relative" &&
        covers[0].getAttribute("href") === href;
    });
  });
  const head = document.querySelector("main th").getBoundingClientRect();
  const filter = document.querySelector("main .mantine-SegmentedControl-root").getBoundingClientRect();
  const main = document.querySelector("main").getBoundingClientRect();
  for (const [part, x, y] of [
    ["header", head.right - 2, head.y + head.height / 2],
    ["filter", filter.x + filter.width / 2, filter.top - 3],
    ["empty", main.right - 10, innerHeight - 12],
  ]) {
    const hit = clickAt(x, y);
    await new Promise(requestAnimationFrame);
    checked[`${page}_${part}_no_navigation`] = !!hit && !hit.closest("a, button, input, label") && location.hash === address;
    if (location.hash !== address) {
      location.hash = address;
      await until(ready);
    }
  }
  for (const part of ["first", "last"]) {
    const row = rows()[Math.floor(rows().length / 2)];
    const name = row.querySelector("a:not([aria-hidden=true])");
    const href = name.getAttribute("href");
    const title = name.textContent;
    const cell = part === "first" ? row.cells[0] : row.cells[row.cells.length - 1];
    const rect = cell.getBoundingClientRect();
    const hit = clickAt(rect.left + 2, rect.y + rect.height / 2);
    await new Promise(requestAnimationFrame);
    checked[`${page}_${part}_cell_targets_row`] = hit?.matches("a[aria-hidden=true]") === true &&
      hit.parentElement === cell && hit.getAttribute("href") === href && location.hash === href;
    if (location.hash === href) await until(() => document.querySelector("main h1")?.textContent === title);
    location.hash = address;
    await until(ready);
  }
}

async function checkInteractions() {
  report.step = "run actions";
  const checked = report.interactions;
  const headButton = document.querySelector("main button[aria-label='Actions on the run']");
  await menu(headButton, "Rename…");
  const name = await until(() => modal()?.querySelector("input"));
  name?.focus();
  name?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  await until(() => !modal() && document.activeElement === headButton);
  checked.escape_keeps_call = location.hash === "#/runs/7/call/7/x" && visible(document.querySelector("[data-call='7/x'][data-opened] pre"));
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
  await checkRowCovers("runs");
  report.step = "run actions";
  const rowLink = rowOf(7)?.querySelector("a");
  recordCursor("row_link", rowLink);
  recordCursor("row_overlay", rowOf(7)?.querySelector("a[aria-hidden=true]"));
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
  const modelHit = !!modelRect && document.elementFromPoint(modelRect.x + modelRect.width / 2, modelRect.y + modelRect.height / 2)?.closest("[title]") === model;
  const modelHidden = !!modelRect && modelRect.width === 0 && getComputedStyle(model.closest("td")).display === "none";
  checked.model_title_above_link = modelHit || modelHidden;
  await menu(firstButton, "Rename…");
  enter(modal()?.querySelector("input"), "Unsent name");
  // The DOM value changes before React commits it to the retained form.
  await new Promise(requestAnimationFrame);
  const closingRename = modal();
  const renameHeight = closingRename?.getBoundingClientRect().height;
  buttonNamed(closingRename, "Cancel")?.click();
  // Measured before the fade's own timer can end; a later look can find the dialog gone.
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
  await until(() => calls.length > beforeKill);
  checked.kill_targets_hidden_row = calls.slice(beforeKill).some(({ path, body }) => path.endsWith("/KillSession") && body.sessionId === "7");
  enter(document.querySelector("input[aria-label='Search by name, number or project']"), "");
  await until(() => rowOf(7));

  location.hash = "#/projects";
  await until(() => document.querySelector("button[aria-label='New run in shop']"));
  await checkRowCovers("projects");
  report.step = "project actions";
  document.querySelector("button[aria-label='New run in shop']")?.click();
  const form = await until(() => [...document.querySelectorAll(".mantine-Drawer-content")].find(visible));
  checked.row_presets_project = form?.querySelector("input.mantine-Select-input")?.value.includes("/work/shop") === true;
  const task = form?.querySelector("textarea");
  enter(task, "keep this row draft");
  await until(() => buttonNamed(form, "Start")?.disabled === false);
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
    report.step = `back to project ${tab}`;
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
  "#/runs/7/process/server-1": "Check",
  "#/pipelines": "Pipelines",
  "#/environments": "Environments",
  "#/secrets": "Secrets",
};

const MISSING = 10000;
const VIEWS = {
  subagent: ["/subagent/8", "[aria-current][href$='/subagent/8']", "inspect"],
  nested: ["/subagent/9", "[aria-current][href$='/subagent/9']", "nested"],
  process: ["/process/server-1", "[aria-label=Output] pre"],
  conversation: ["", "[aria-current][href$='/runs/7']"],
};

const sides = (log) =>
  [document.querySelector("nav[aria-label='The run']"), log].flatMap((element) => {
    const box = element?.closest("section")?.getBoundingClientRect();
    return box?.width ? [box.left, box.top, box.width] : [MISSING, MISSING, MISSING];
  });
const farthest = (before, after) => Math.max(...before.map((value, i) => Math.abs(value - after[i])));

// Measure after the client's older observer has restored the reader's place.
const measured = (element) => new Promise((done, reject) => {
  const timer = setTimeout(() => {
    observer.disconnect();
    reject(new Error("No resize measurement within 10s"));
  }, 10_000);
  const observer = new ResizeObserver(() => {
    clearTimeout(timer);
    observer.disconnect();
    requestAnimationFrame(done);
  });
  observer.observe(element);
});

async function measureOpening(log) {
  report.step = "opening a call";
  const before = sides(log);
  const fold = log.querySelector("button[aria-expanded=false]");
  if (!fold || before.includes(MISSING)) throw new Error("does not contain call: the run has no tree or fold");
  fold.scrollIntoView({ block: "center" });
  fold.click();
  const row = await until(() => log.querySelector("[data-call='7/x'] button"));
  row.click();
  const shown = () => log.querySelector("[data-call='7/x'][data-opened] pre");
  await until(shown);
  await measured(log.firstElementChild);
  report.sides_moved.call = farthest(before, sides(log));

  report.step = "call row cut by the log's top edge";
  log.scrollTop += row.getBoundingClientRect().top - log.getBoundingClientRect().top + 4;
  await pause(200);
  const cut = row.getBoundingClientRect().top - log.getBoundingClientRect().top;
  if (cut >= 0 || cut < -16) throw new Error(`Call row is not cut by the top edge: ${cut}`);
  for (const name of ["closed", "opened"]) {
    report.step = `call ${name} at the top edge`;
    const place = row.getBoundingClientRect().top;
    row.click();
    await until(() => row.getAttribute("aria-expanded") === String(name === "opened"));
    await until(() => !!shown() === (name === "opened"));
    await measured(log.firstElementChild);
    await pause(200);
    report.row_moved[name] = Math.abs(row.getBoundingClientRect().top - place);
  }

  for (const [name, [address, selector, title]] of Object.entries(VIEWS)) {
    report.step = `opening ${name}`;
    const link = await until(() => document.querySelector(`nav[aria-label='The run'] a[href='#/runs/7${address}']`));
    link.click();
    await until(() => document.querySelector(selector) &&
      (!title || document.querySelector("nav[aria-label='Above in the run'] h2")?.textContent === title));
    await pause(200);
    report.sides_moved[name] = farthest(before, sides(log));
  }

  let scrolled = false;
  log.addEventListener("scroll", () => { scrolled = true; }, { once: true });
  log.scrollTop = log.scrollHeight / 2;
  await until(() => scrolled);
  await pause(200);
  for (const name of ["closed", "opened"]) {
    report.step = `call ${name} above the view`;
    const top = log.getBoundingClientRect().top;
    const block = [...log.querySelectorAll("p, pre, table")].find((element) => element.getBoundingClientRect().bottom > top);
    const place = block.getBoundingClientRect().top;
    const height = log.scrollHeight;
    row.click();
    await until(() => Math.abs(log.scrollHeight - height) > 200);
    await measured(log.firstElementChild);
    report.place_moved[name] = Math.abs(block.getBoundingClientRect().top - place);
  }

  report.step = "Escape in a call outside the view";
  const inView = (element) => {
    const rect = element.getBoundingClientRect();
    const view = log.getBoundingClientRect();
    return rect.top >= view.top - 1 && rect.bottom <= view.bottom + 1;
  };
  const call = row.closest("[data-call]");
  call.focus({ preventScroll: true });
  const outOfView = !inView(row);
  call.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  await until(() => row.getAttribute("aria-expanded") === "false");
  await measured(log.firstElementChild);
  report.escape_shows_row = outOfView && inView(row) && document.activeElement === row;

  report.step = "address opens a closed fold";
  location.hash = "#/runs/7/call/7/x";
  await until(shown);
  fold.click();
  await until(() => !shown());
  const closed = !shown();
  document.querySelector("nav[aria-label='The run'] a[href='#/runs/7/subagent/8']").click();
  await until(() => document.querySelector(VIEWS.subagent[1]));
  location.hash = "#/runs/7/call/7/x";
  report.address_opens_fold = closed && !!await until(shown);
}

async function checkPage() {
  report.step = "initial New run";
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
    await until(() => !dialog.querySelector("button[type=submit]").disabled);
    dialog.querySelector("button[type=submit]").click();
  }
  const refusal = await until(() => dialog?.querySelector("[role=alert]"));
  const shown = visible(dialog);
  const refused = visible(refusal);
  const kept = task?.value ?? "";
  const navbar = document.querySelector(".mantine-AppShell-navbar");
  const main = document.querySelector(".mantine-AppShell-main");
  Object.assign(report, {
    inline_ran: window.inlineRan === true,
    navbar_width: navbar?.getBoundingClientRect().width ?? 0,
    main_padding: main ? parseFloat(getComputedStyle(main).paddingLeft) : 0,
    dialog_shown: shown,
    refusal_shown: refused,
    kept_text: kept,
    log_scrolls: false,
    log_fits: false,
    sides_moved: {},
    place_moved: {},
    row_moved: {},
    escape_shows_row: false,
    address_opens_fold: false,
    images: 0,
    conversation_fits: false,
    fonts: [],
  });
  report.step = "conversation layout";
  location.hash = "#/runs/7";
  const table = await until(() => document.querySelector(".mantine-AppShell-main .tw"));
  await document.fonts.ready;
  const log = document.querySelector("[role=region][aria-label=Conversation]");
  const message = document.querySelector("textarea[aria-label=Message]");
  const page = document.documentElement;
  report.log_scrolls = log.scrollHeight > log.clientHeight && log.getBoundingClientRect().bottom <= innerHeight;
  report.log_fits = log.scrollWidth <= log.clientWidth && table.scrollWidth > table.clientWidth;
  await measureOpening(log);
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
  for (const [address, heading] of Object.entries(PAGES)) {
    report.step = `page ${address}`;
    location.hash = address;
    const tab = address.startsWith("#/projects/") ? address.split("/")[3] ?? "runs" : null;
    await until(() => document.querySelector("main h1")?.textContent === heading &&
      (!tab || document.querySelector("main [role=tab][aria-selected=true]")?.textContent.toLowerCase() === tab));
    await until(() => !document.querySelector("main .mantine-Loader-root") &&
      !document.querySelector("main").textContent.includes("Loading…"));
    if (tab) await until(() => [...document.querySelectorAll("main span")].some((el) => el.firstChild?.textContent === "Box"));
    report.pages[address] = document.querySelector("main").innerText;
  }
  report.step = "complete";
}

window.addEventListener("load", async () => {
  try {
    await checkPage();
  } catch (error) {
    report.error = error.stack ?? String(error);
  }
  await send("/probe-report", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(report),
  });
});
