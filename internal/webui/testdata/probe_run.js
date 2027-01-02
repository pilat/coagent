const PAGES = {
  "#/projects": "Projects",
  "#/projects/%2Fwork%2Fshop": "shop",
  "#/projects/%2Fwork%2Fshop/chat": "shop",
  "#/projects/%2Fwork%2Fshop/pipelines": "shop",
  "#/projects/%2Fwork%2Fshop/pipelines/17": "Checked change",
  "#/projects/%2Fwork%2Fshop/environment": "shop",
  "#/projects/%2Fwork%2Fgone/pipelines": "gone",
  "#/projects/%2Fwork%2Fgone/pipelines/18": "Unlisted pipeline",
  "#/pipelines": "Pipelines",
  "#/runs": "Runs",
  "#/sessions": "Sessions",
  "#/runs/7": "Check",
  "#/runs/7/process/server-1": "Check",
  "#/projects/%2Fwork%2Fshop/sessions": "shop",
  "#/sessions/7": "Check",
  "#/sessions/7/process/server-1": "Check",
  "#/environments": "Environments",
  "#/secrets": "Secrets",
  "#/ssh": "SSH names",
  "#/providers": "Providers",
  "#/models": "Models",
};

const MISSING = 10000;
const headingText = () => document.querySelector("main h1 input")?.value ?? document.querySelector("main h1")?.textContent;
const VIEWS = {
  subagent: ["/subagent/8", "[aria-current][href$='/subagent/8']", "inspect"],
  nested: ["/subagent/9", "[aria-current][href$='/subagent/9']", "nested"],
  process: ["/process/server-1", "[aria-label=Output] pre"],
  conversation: ["", "[aria-current][href$='/sessions/7']"],
};

const sides = (log) =>
  [document.querySelector("nav[aria-label='The session']"), log].flatMap((element) => {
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
  await pointAt(fold, true);
  const row = await until(() => log.querySelector("[data-call='7/x'] button"));
  await pointAt(row, true);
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
    await pointAt(row, true);
    await until(() => row.getAttribute("aria-expanded") === String(name === "opened"));
    await until(() => !!shown() === (name === "opened"));
    await measured(log.firstElementChild);
    await pause(200);
    report.row_moved[name] = Math.abs(row.getBoundingClientRect().top - place);
  }

  for (const [name, [address, selector, title]] of Object.entries(VIEWS)) {
    report.step = `opening ${name}`;
    const link = await until(() => document.querySelector(`nav[aria-label='The session'] a[href='#/sessions/7${address}']`));
    await pointAt(link, true);
    await until(() => document.querySelector(selector) &&
      (!title || document.querySelector("nav[aria-label='Above in the session'] h2")?.textContent === title));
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
  location.hash = "#/sessions/7/call/7/x";
  await until(shown);
  fold.click();
  await until(() => !shown());
  const closed = !shown();
  document.querySelector("nav[aria-label='The session'] a[href='#/sessions/7/subagent/8']").click();
  await until(() => document.querySelector(VIEWS.subagent[1]));
  location.hash = "#/sessions/7/call/7/x";
  report.address_opens_fold = closed && !!await until(shown);
}

async function checkPage() {
  report.step = "New run keeps its inputs after a refused start";
  location.hash = "#/runs";
  const button = await until(() => buttonNamed(document.querySelector("main"), "New run"));
  button.click();
  const dialog = await until(() => [...document.querySelectorAll("[role=dialog]")].find(visible));
  const task = () => dialog.querySelector("textarea");
  const project = dialog.querySelector("input.mantine-Select-input");
  recordCursor("shell_menu", document.querySelector(".mantine-AppShell-navbar a[href='#/projects']"));
  await until(() => document.activeElement === project);
  report.interactions.new_run_asks_for_project = project.value === "" && dialog.querySelector("button[type=submit]").disabled;
  recordCursor("disabled_control", dialog.querySelector("button[type=submit]:disabled"));
  await checkProjectPicker(dialog, task);
  report.step = "submit the refused run";
  await pickShop(project);
  const field = await until(task);
  await pointAt(field, true);
  field.select();
  await input({ text: "keep me" });
  await until(() => dialog.querySelector("button[type=submit]")?.disabled === false);
  await pointAt(dialog.querySelector("button[type=submit]"), true);
  await until(() => buttonNamed(dialog, "Cancel")?.disabled);
  await input({ key: "Escape" });
  report.interactions.busy_form_stays = visible(dialog) && buttonNamed(dialog, "Cancel")?.disabled === true;
  const refusal = await until(() => dialog.querySelector("[role=alert]"));
  const shown = visible(dialog);
  const refused = visible(refusal) && refusal.textContent.includes("Start refused");
  const kept = task()?.value ?? "";
  report.interactions.refusal_keeps_place = project.value === "shop · /work/shop";
  await pointAt(buttonNamed(dialog, "Cancel"), true);
  await until(() => !visible(dialog));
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
  location.hash = "#/sessions/7";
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
    const projectTab = address.startsWith("#/projects/") && address.split("/").length < 5;
    const tab = projectTab ? address.split("/")[3] ?? "pipelines" : null;
    await until(() => headingText() === heading &&
      (!tab || document.querySelector("main [role=tab][aria-selected=true]")?.textContent.toLowerCase() === tab));
    await until(() => !document.querySelector("main .mantine-Loader-root") &&
      !document.querySelector("main").textContent.includes("Loading…"));
    if (tab) await until(() => [...document.querySelectorAll("main span")].some((el) => el.firstChild?.textContent === "Box"));
    if (address.endsWith("/pipelines/17")) await checkPipeline();
    if (address.endsWith("/pipelines/18")) {
      await until(() => document.querySelector("main .react-flow__node[data-id=Inspect]"));
      const nodes = [...document.querySelectorAll("main .react-flow__node")];
      report.interactions.scoped_pipeline_drawn = nodes.length === 2 && nodes.every((node) => {
        const box = node.getBoundingClientRect();
        return box.width > 0 && box.height > 0;
      });
    }
    if (address === "#/pipelines") {
      const listed = await until(() => document.querySelector("main tbody")?.textContent.includes("Checked change"));
      report.interactions.global_pipelines_keep_scope = listed &&
        !document.querySelector("main").textContent.includes("Unlisted pipeline");
    }
    report.pages[address] = `${headingText()}\n${document.querySelector("main").innerText}`;
    report.titles[address] = document.title;
    report.step = `configuration bar on ${address}`;
    const bar = await until(() => [...document.querySelectorAll("[role=status]")]
      .find((element) => element.textContent.includes("waits for a restart")));
    report.interactions[`configuration_bar_${address}`] = visible(bar) &&
      bar.getBoundingClientRect().top >= document.querySelector("header").firstElementChild.getBoundingClientRect().bottom - 1 &&
      !document.querySelector("[role=region][aria-label=Conversation]")?.contains(bar);
  }
  await checkScopedPipelineEdits();
  await checkNewPipelineEdits();
  await checkScopedPipelineCreation();
  report.step = "complete";
}
