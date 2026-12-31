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

async function checkHeldOrder() {
  report.step = "held order";
  const checked = report.interactions;
  const rows = () => [...document.querySelectorAll("main tbody tr")];
  const order = () => rows().map((row) => row.querySelector("a").getAttribute("href")).join(" ");
  const last = rows().at(-1);
  const before = order();
  await pointAt(last);
  await until(() => last.matches(":hover"));
  changedRun = { id: last.querySelector("a").getAttribute("href").split("/").pop(), state: "RUNTIME_STATE_ERROR" };
  event({ sessionId: changedRun.id, type: "SESSION_EVENT_TYPE_ACTIVITY" });
  checked.held_row_updates = !!await until(() => last.textContent.includes("Error"));
  // The client draws every second; the order must survive that.
  await pause(1200);
  checked.order_held = order() === before;
  await pointAt(document.querySelector("main h1"));
  checked.order_released = !!await until(() => order() !== before && rows()[0].textContent.includes("Error"));
  const menuCount = document.querySelector(".mantine-AppShell-navbar [aria-label='1 run needs you']");
  const filter = [...document.querySelectorAll("main label")].find((label) => label.textContent.startsWith("Needs you"));
  checked.menu_count_matches_filter = menuCount?.textContent === "1" && filter?.textContent === "Needs you 1" &&
    document.title === "(1) Runs · coagent";
  changedRun = null;
  event({ sessionId: "7", type: "SESSION_EVENT_TYPE_ACTIVITY" });
  await until(() => document.title === "Runs · coagent" && order() === before);

  // Enter in a dialog gives a visible focus back to the row, although nobody is in the list any more.
  const button = rows().at(-1).querySelector("button[aria-label='Actions on the run']");
  await menu(button, "Rename…");
  await until(() => document.activeElement === modal()?.querySelector("input"));
  await input({ enter: true });
  await until(() => !modal() && document.activeElement === button);
  changedRun = { id: "7", state: "RUNTIME_STATE_ERROR" };
  event({ sessionId: "7", type: "SESSION_EVENT_TYPE_ACTIVITY" });
  await until(() => document.title === "(1) Runs · coagent");
  await pause(1200);
  checked.keyboard_holds_order = order() === before;
  await pointAt(document.querySelector("main .mantine-SegmentedControl-root"));
  checked.order_released_after_dialog = !!await until(() => order() !== before);
  changedRun = null;
  event({ sessionId: "7", type: "SESSION_EVENT_TYPE_ACTIVITY" });
  await until(() => document.title === "Runs · coagent");
}

async function checkPlaceInList() {
  report.step = "place in a long list";
  const checked = report.interactions;
  const choose = (value) => document.querySelector(`main input[type=radio][value=${value}]`)?.click();
  const long = () => document.querySelectorAll("main tbody tr").length === 40;
  const openProject = async () => {
    location.hash = "#/projects/%2Fwork%2Fshop";
    await until(() => document.querySelector("main h1")?.textContent === "shop");
  };
  await openProject();
  choose("ended");
  await until(long);
  location.hash = "#/runs";
  await until(() => document.querySelector("main h1")?.textContent === "Runs");
  choose("ended");
  await until(long);
  window.scrollTo(0, 700);
  await until(() => window.scrollY === 700);
  await pause(100);
  await openProject();
  await until(long);
  await pause(100);
  checked.page_opens_at_top = window.scrollY === 0;
  choose("live");
  history.back();
  checked.back_keeps_place = !!await until(() => long() && window.scrollY === 700);
  choose("live");
  await until(() => document.querySelectorAll("main tbody tr").length === 3);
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
  const rename = modal();
  const renameInput = rename.querySelector("input");
  enter(renameInput, "Pending rename");
  await new Promise(requestAnimationFrame);
  buttonNamed(rename, "Save").click();
  await until(() => buttonNamed(rename, "Save").hasAttribute("data-loading"));
  renameInput.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  rename.querySelector("button[aria-label=Close]").click();
  buttonNamed(rename, "Cancel").click();
  checked.rename_waits_for_answer = modal() === rename && buttonNamed(rename, "Cancel").disabled;
  await until(() => rename.querySelector("[role=alert]"));
  checked.rename_keeps_refusal = modal() === rename && renameInput.value === "Pending rename" &&
    rename.querySelector("[role=alert]").textContent.includes("Rename refused");
  enter(renameInput, "Check");
  await new Promise(requestAnimationFrame);
  buttonNamed(modal(), "Save")?.click();
  checked.saved_focus_returns = !!await until(() => !modal() && document.activeElement === headButton);
  await menu(headButton, "Kill…");
  buttonNamed(modal(), "Kill this run")?.click();
  await pause(100);
  checked.kill_waits_for_answer = buttonNamed(modal(), "Kill this run")?.hasAttribute("data-loading") === true &&
    buttonNamed(modal(), "Cancel")?.disabled === true;
  checked.kill_focus_returns = !!await until(() => !modal() && document.activeElement === headButton);

  location.hash = "#/runs";
  const rowOf = (id) => document.querySelector(`main tbody a[href='#/runs/${id}']`)?.closest("tr");
  await until(() => rowOf(8));
  await checkHeldOrder();
  await checkPlaceInList();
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
  checked.row_presets_project = form.querySelector(".mantine-Drawer-title")?.textContent === "New run in shop" &&
    form.querySelectorAll("input.mantine-Select-input").length === 1 &&
    !form.querySelector(".mantine-SegmentedControl-root");
  const task = form?.querySelector("textarea");
  await until(() => document.activeElement === task);
  enter(task, "keep this row draft");
  await until(() => buttonNamed(form, "Start")?.disabled === false);
  buttonNamed(form, "Start")?.click();
  await until(() => buttonNamed(form, "Cancel")?.disabled);
  form?.querySelector("button[aria-label=Close]")?.click();
  task?.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
  document.querySelector(".mantine-Drawer-overlay")?.click();
  checked.busy_form_stays = visible(form) && buttonNamed(form, "Cancel")?.disabled === true;
  await until(() => form?.querySelector("[role=alert]"));
  checked.row_starts_in_project = calls.some(({ path, body }) =>
    path.endsWith("/CreateSession") && body.workDir === "/work/shop");
  buttonNamed(form, "Cancel")?.click();
  await until(() => !visible(form));
  document.querySelector("button[aria-label='New run in notes']")?.click();
  const next = await until(() => [...document.querySelectorAll(".mantine-Drawer-content")].find(visible));
  checked.new_project_keeps_draft = next?.querySelector("textarea")?.value === "keep this row draft";
  checked.new_project_clears_refusal = !next.querySelector("[role=alert]") &&
    next.querySelector(".mantine-Drawer-title")?.textContent === "New run in notes" &&
    next.querySelectorAll("input.mantine-Select-input").length === 1;
  buttonNamed(next, "Cancel")?.click();
  await until(() => !visible(next));
  const projectAddress = `#/projects/${encodeURIComponent("/work/100% #проект")}`;
  for (const tab of ["runs", "pipelines", "environment"]) {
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
  checked.tab_is_link = document.querySelector("main [role=tab]")?.tagName === "A";
  const brand = document.querySelector(".mantine-AppShell-header a[aria-label='coagent, home']");
  brand?.focus();
  const brandStyle = brand && getComputedStyle(brand);
  checked.brand_focus_ring = document.activeElement === brand && brandStyle?.outlineStyle === "solid" &&
    parseFloat(brandStyle.outlineWidth) > 0 && brandStyle.cursor === "pointer" && brandStyle.textDecorationLine === "none";
  await checkProviderModels();
  await checkNamedBox();
  return checked;
}

async function checkNamedBox() {
  report.step = "named box actions";
  location.hash = "#/environments";
  const trigger = await until(() => document.querySelector("main button[aria-label='Actions on the box of shop for node:22']"));
  await pointAt(trigger, true);
  const dropdown = await until(() => document.getElementById(trigger.getAttribute("aria-controls")));
  const items = [...dropdown.querySelectorAll("[role=menuitem]")];
  const home = items.find((item) => item.textContent.startsWith("Remove with home files"));
  report.interactions.named_box_shared_home = home?.getAttribute("data-disabled") === "true" || home?.hasAttribute("disabled");
  const recreate = items.find((item) => item.textContent.startsWith("Recreate the box"));
  await pointAt(recreate, true);
  const question = await until(modal);
  report.interactions.named_box_question = question.textContent.includes("Recreate the box of shop for node:22?") &&
    question.textContent.includes("node:22") && !question.textContent.includes("image:new");
  await pointAt(buttonNamed(question, "Cancel"), true);
  await until(() => !modal());
}

async function checkProviderModels() {
  report.step = "providers and models";
  const checked = report.interactions;
  const providers = document.querySelector(".mantine-AppShell-navbar a[href='#/providers']");
  await pointAt(providers, true);
  await until(() => document.querySelector("main h1")?.textContent === "Providers" && buttonNamed(document.querySelector("main"), "Test connection"));
  await pointAt(buttonNamed(document.querySelector("main"), "Test connection"), true);
  await until(() => document.querySelector("main [role=status]")?.textContent.includes("Accepted at"));
  checked.provider_connection = calls.some(({ path, body }) => path.endsWith("/ListProviderModels") &&
    JSON.stringify(body) === JSON.stringify({ provider: { name: "main", driver: "openai" } }));
  await pointAt(document.querySelector("main button[aria-label='Remove main']"), true);
  const used = await until(modal);
  checked.provider_used = used.textContent.includes("These models need it") && used.textContent.includes("vendor/model") &&
    !buttonNamed(used, "Remove provider");
  await pointAt(buttonNamed(used, "Close"), true);
  await until(() => !modal());
  await pointAt(document.querySelector("main a[href='#/models/main']"), true);
  await until(() => document.querySelector("main h1")?.textContent === "Models" && document.querySelector("main tbody"));
  checked.models_provider_filter = location.hash === "#/models/main" && document.querySelector("main").textContent.includes("Models of main");
  const edit = [...document.querySelectorAll("main tbody button")].find((button) => button.textContent === "main/Test model");
  await pointAt(edit, true);
  const panel = await until(() => [...document.querySelectorAll(".mantine-Drawer-content")].find(visible));
  checked.model_edit = panel.textContent.includes("Edit main/Test model") && panel.textContent.includes("Tags (optional)") &&
    buttonNamed(panel, "Save")?.disabled === true;
  await pointAt(buttonNamed(panel, "Cancel"), true);
  await until(() => !visible(panel));
}
