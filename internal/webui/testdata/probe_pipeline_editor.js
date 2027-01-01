async function chooseBashWithKeyboard() {
  const next = await until(() => document.querySelector("main aside input[aria-label='Add what follows']"));
  const choices = [];
  next.focus();
  await input({ key: "ArrowDown" });
  const list = await until(() => {
    const element = document.getElementById(next.getAttribute("aria-controls"));
    return visible(element) && element.querySelectorAll("[role=option]").length && element;
  });
  const options = [...list.querySelectorAll("[role=option]")];
  // An existing Bash is also offered; the new-block group comes first.
  const wanted = options.find((option) => option.textContent === "Bash");
  if (!wanted) throw new Error("New block does not offer Bash");
  for (let attempt = 0; attempt <= options.length; attempt++) {
    const option = list.querySelector("[data-combobox-selected]");
    if (option) await until(() => next.getAttribute("aria-activedescendant") === option.id);
    choices.push({ text: option?.textContent, active: document.activeElement?.getAttribute("aria-label"),
      tag: document.activeElement?.tagName, connected: next.isConnected, expanded: next.getAttribute("aria-expanded") });
    if (option === wanted) {
      await input({ enter: true });
      return;
    }
    await input({ key: "ArrowDown" });
  }
  throw new Error(`What follows did not offer Bash to the keyboard: ${JSON.stringify({ choices, value: next.value,
    options: [...document.querySelectorAll("[role=option]")].filter(visible).map((option) => option.textContent),
    dialogs: [...document.querySelectorAll(".mantine-Modal-content")].filter(visible).map((dialog) => dialog.textContent.slice(0, 60)) })}`);
}

const newPipelineSaves = () => pipelineSaves().filter(({ body }) => !body.pipeline.id || body.pipeline.id === "0");

async function checkPipelineMenuCancellation(opener, interaction) {
  await pipelinePointAt(opener);
  const dropdown = await until(() => {
    const element = document.getElementById(opener.getAttribute("aria-controls"));
    return visible(element) && element;
  });
  await until(() => dropdown.contains(document.activeElement));
  await input({ key: "Escape" });
  await until(() => !visible(dropdown));
  await pause(250);
  report.interactions[interaction] = document.activeElement === opener;
}

async function checkPipelineInsertCancellation(canvas) {
  report.step = "Escape returns focus from Insert";
  await pipelinePointAt(canvas.querySelector(".react-flow__node[data-id=Fix]"));
  const insert = await until(() => buttonNamed(document.querySelector("main aside"), "Insert"));
  await checkPipelineMenuCancellation(insert, "pipeline_insert_cancel_returns_focus");
  await pipelinePointAt(document.querySelector("main aside button[aria-label=Close]"));
  await until(() => !document.querySelector("main aside"));
}

async function checkPipelinePanelFocus(canvas) {
  report.step = "Enter from What follows puts focus in the replacement connection panel";
  await pipelinePointAt(canvas.querySelector(".react-flow__node[data-id=Fix]"));
  const follow = await until(() => document.querySelector("main aside li button"));
  follow.focus();
  await input({ enter: true });
  const panel = await until(() => {
    const element = document.querySelector("main aside");
    return element?.getAttribute("aria-label") === "Fix back to Lint" && element;
  });
  await until(() => panel.contains(document.activeElement));
  report.interactions.pipeline_replacement_panel_keeps_focus = document.activeElement.tagName !== "BODY";
  await pipelinePointAt(panel.querySelector("button[aria-label=Close]"));
  await until(() => !document.querySelector("main aside"));
}

async function checkPipelineListEscape(canvas) {
  report.step = "Escape closes an open list before its panel";
  await pipelinePointAt(canvas.querySelector(".react-flow__node[data-id=Fix]"));
  const model = await until(() => document.querySelector("main aside input[role=combobox]"));
  await pipelinePointAt(model);
  await until(() => model.getAttribute("aria-expanded") === "true");
  await input({ key: "Escape" });
  await until(() => model.getAttribute("aria-expanded") !== "true");
  await pause(150);
  const kept = model.isConnected;
  model.focus();
  await input({ key: "Escape" });
  await until(() => !document.querySelector("main aside"));
  report.interactions.pipeline_escape_closes_list_first = kept;
}

async function backInPipelineHistory() {
  await new Promise((resolve, reject) => {
    const timeout = setTimeout(() => {
      window.removeEventListener("popstate", changed);
      reject(new Error("Back did not change history within 3s"));
    }, 3000);
    const changed = () => {
      clearTimeout(timeout);
      resolve();
    };
    window.addEventListener("popstate", changed, { once: true });
    history.back();
  });
  await pause(50);
}

async function addPipelineStartSettings() {
  const aside = () => document.querySelector("main aside[aria-label='Run starts']");
  await pipelinePointAt(pipelineButton("Inputs"));
  await pipelinePointAt(await until(() => buttonNamed(aside(), "Add input")));
  await pipelinePointAt(pipelineButton("Schedules"));
  await pipelinePointAt(await until(() => buttonNamed(aside(), "Add schedule")));
  await pipelinePointAt(await until(() => aside()?.querySelector("input[value='Weekdays at']")));
  await pipelinePointAt(await until(() => [...document.querySelectorAll("[role=option]")]
    .find((option) => visible(option) && option.textContent === "Every day at")));
  const time = await until(() => aside()?.querySelector("input[type=time]"));
  enter(time, "02:00");
  const task = await until(() => [...(aside()?.querySelectorAll("textarea") ?? [])].find((field) =>
    document.querySelector(`label[for='${field.id}']`)?.textContent === "task"));
  await pipelinePointAt(task);
  await input({ text: "Check the folder" });
}

async function checkNewPipelineEdits() {
  report.step = "open a new pipeline through its project link";
  const checked = report.interactions;
  const project = "#/projects/%2Fwork%2Fshop/pipelines";
  location.hash = project;
  const fresh = await until(() => [...document.querySelectorAll("main a")]
    .find((link) => link.textContent.includes("New pipeline") && link.getAttribute("href") === `${project}/new`));
  await pipelinePointAt(fresh, true);
  await until(() => location.hash === `${project}/new` && document.querySelector("main h1 input"));
  const creates = newPipelineSaves().length;
  const name = "Browser pipeline";
  const title = document.querySelector("main h1 input");
  await pipelinePointAt(title, true);
  title.select();
  await input({ text: name });
  await input({ enter: true });
  report.step = "Escape returns focus from Add the first block";
  const first = await until(() => document.querySelector("main button[aria-label='Add the first block']"));
  await checkPipelineMenuCancellation(first, "pipeline_add_cancel_returns_focus");
  const start = await until(() => document.querySelector("main .react-flow__node[data-id=':start']"));
  await pipelinePointAt(start, true);

  report.step = "add a new pipeline block by keyboard";
  await chooseBashWithKeyboard();
  const script = await until(() => document.querySelector("main aside textarea"));
  script.focus();
  await input({ text: "true" });
  await until(() => script.value === "true");
  checked.pipeline_new_uses_keyboard = headingText() === name && newPipelineSaves().length === creates &&
    !!document.querySelector("main .react-flow__node[data-id=Bash]");

  report.step = "add an input and a schedule";
  await addPipelineStartSettings();

  report.step = "save a new pipeline twice while the answer is pending";
  const save = await until(() => buttonNamed(document.querySelector("main"), "Save"));
  const read = pipelineReads;
  await until(() => !save.disabled);
  await pipelinePointAt(save, true);
  await until(() => newPipelineSaves().length > creates && save.hasAttribute("data-loading"));
  await pointAt(save, true);
  await input({ enter: true });
  await until(() => location.hash.startsWith(`${project}/`) && /\/\d+$/.test(location.hash) &&
    headingText() === name && document.querySelector(`main button[aria-label='Remove ${name}']`));
  const storedAddress = location.hash;
  await until(() => !title.isConnected && pipelineReads > read &&
    buttonNamed(document.querySelector("main"), "Save")?.disabled);
  checked.pipeline_new_save_once = newPipelineSaves().length === creates + 1;
  const startSettings = newPipelineSaves().at(-1).body.pipeline;
  checked.pipeline_start_settings_saved = startSettings.inputs.some(({ name }) => name === "input") &&
    startSettings.schedules.some(({ cron, inputs }) => cron === "0 2 * * *" && inputs.task === "Check the folder");
  checked.pipeline_new_save_releases_guard = !modal() &&
    !document.querySelector("main").textContent.includes("Unsaved changes");
  const imageButton = pipelineButton("Image");
  const imageValue = [...imageButton.querySelectorAll("span")]
    .find((element) => element.textContent === "default" && !element.children.length);
  checked.pipeline_image_button_shape = imageButton.getAttribute("aria-label") === "Image default" &&
    !imageButton.textContent.includes("·") && !!imageValue &&
    getComputedStyle(imageValue).color !== getComputedStyle(imageButton).color &&
    imageButton.querySelector("svg.tabler-icon-box")?.getAttribute("stroke-width") === "1.5";
  const removeButton = document.querySelector(`main button[aria-label='Remove ${name}']`);
  const bar = buttonNamed(document.querySelector("main"), "Undo").parentElement;
  checked.pipeline_remove_in_header = removeButton.textContent === "Remove…" &&
    removeButton.getAttribute("data-variant") === "subtle" && !bar.contains(removeButton);

  await checkPipelineLeaving(project, storedAddress, name);
  await openStoredPipeline(storedAddress, name);
  await editPipelineScript("printf removed");
  await checkPipelineDeletion();

  report.step = "remove an edited pipeline from its editor";
  await pipelinePointAt(document.querySelector(`main button[aria-label='Remove ${name}']`), true);
  const removal = await until(modal);
  const beforeRemove = pipelineReads;
  await pipelinePointAt(buttonNamed(removal, "Remove pipeline"), true);
  await until(() => location.hash === project && headingText() === "shop" && !modal());
  await until(() => pipelineReads > beforeRemove && !document.querySelector("main").textContent.includes(name));
  checked.pipeline_editor_remove_releases_guard = !modal() && location.hash === project;
  checked.pipeline_editor_remove_refreshes_list = !document.querySelector("main").textContent.includes(name);
}

const isLeavingAsked = (address) => modal()?.textContent.includes("Leave without saving?") && location.hash === address;

async function answerPipelineLeaving(address, answer) {
  await until(() => isLeavingAsked(address));
  await pipelinePointAt(buttonNamed(modal(), answer));
  await until(() => !modal());
}

async function openStoredPipeline(address, name) {
  location.hash = address;
  await until(() => headingText() === name && document.querySelector("main .react-flow__node[data-id=Bash]"));
}

async function editPipelineScript(text) {
  await pipelinePointAt(document.querySelector("main .react-flow__node[data-id=Bash]"));
  const script = await until(() => document.querySelector("main aside textarea"));
  await pipelinePointAt(script);
  script.select();
  await input({ text });
  await until(() => script.value === text);
  return script;
}

async function checkPipelineLeaving(project, address, name) {
  const checked = report.interactions;
  const projects = () => document.querySelector(".mantine-AppShell-navbar a[href='#/projects']");
  report.step = "stay after a menu link";
  const script = await editPipelineScript("printf draft");
  const isKept = () => location.hash === address && script.isConnected && script.value === "printf draft";
  await pipelinePointAt(projects());
  await until(() => isLeavingAsked(address));
  checked.pipeline_leave_asks_once = [...document.querySelectorAll(".mantine-Modal-content")].filter(visible).length === 1;
  await answerPipelineLeaving(address, "Cancel");
  checked.pipeline_stay_keeps_draft = isKept();

  // The cancelled link left a second entry of this page, over which Back goes without a question.
  await backInPipelineHistory();
  checked.pipeline_stay_keeps_history = !modal() && isKept();
  for (const time of ["first", "second"]) {
    report.step = `${time} Back asks after staying`;
    await backInPipelineHistory();
    await answerPipelineLeaving(address, "Cancel");
    checked.pipeline_stay_keeps_history &&= isKept();
  }

  report.step = "leave by Back";
  await backInPipelineHistory();
  await answerPipelineLeaving(address, "Leave without saving");
  await until(() => location.hash === project && headingText() === "shop");
  checked.pipeline_leaves_by_back = !script.isConnected;

  report.step = "leave by a menu link";
  await openStoredPipeline(address, name);
  await editPipelineScript("printf again");
  await pipelinePointAt(projects());
  await answerPipelineLeaving(address, "Leave without saving");
  await until(() => location.hash === "#/projects" && headingText() === "Projects");
  checked.pipeline_leaves_by_link = !document.querySelector("main .react-flow");
}

async function checkPipelineDeletion() {
  report.step = "add a second block to check deletion by real keys";
  const canvas = document.querySelector("main .react-flow");
  await pipelinePointAt(canvas.querySelector(".react-flow__node[data-id=Bash]"), true);
  await chooseBashWithKeyboard();
  const added = await until(() => canvas.querySelector(".react-flow__node[data-id='Bash 2']"));
  await pipelinePointAt(added, true);
  added.focus();
  const count = canvas.querySelectorAll(".react-flow__node").length;

  report.step = "Delete twice removes one block and leaves the neighbour focused without selecting it";
  await input({ key: "Delete" });
  await until(() => !canvas.querySelector(".react-flow__node[data-id='Bash 2']"));
  const neighbour = canvas.querySelector(".react-flow__node[data-id=Bash]");
  await until(() => document.activeElement === neighbour);
  const closed = !document.querySelector("main aside");
  const cleared = !canvas.querySelector(".react-flow__node.selected, .react-flow__edge.selected");
  await input({ key: "Delete" });
  await pause(150);
  const remains = canvas.querySelectorAll(".react-flow__node").length === count - 1 && neighbour.isConnected;
  report.interactions.pipeline_delete_closes_panel = closed;
  report.interactions.pipeline_delete_focuses_without_selecting = cleared && document.activeElement === neighbour;
  report.interactions.pipeline_delete_twice_removes_one = remains;
  if (!closed || !cleared || !remains) {
    throw new Error(`Delete did not leave an unselected neighbour: ${JSON.stringify({ closed, cleared, remains })}`);
  }
}
