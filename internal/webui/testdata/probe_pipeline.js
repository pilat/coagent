async function checkPipeline() {
  report.step = "pipeline drawing";
  const checked = report.interactions;
  const canvas = await until(() => document.querySelector("main .react-flow"));
  const nodes = () => [...canvas.querySelectorAll(".react-flow__node")];
  const edges = () => [...canvas.querySelectorAll(".react-flow__edge")];
  const names = ["Implement", "Lint", "Push", "Fix"];
  await until(() => nodes().length === 5 && edges().length === 5);
  report.step = "pipeline title is editable";
  const title = await until(() => document.querySelector("main h1 input"));
  checked.pipeline_editable_title = title.value === "Checked change";
  checked.pipeline_cards_drawn = nodes().every((node) => {
    const box = node.getBoundingClientRect();
    return box.width > 0 && box.height > 0;
  }) && names.every((name) => nodes().some((node) => node.textContent.includes(name)));
  checked.pipeline_lines_drawn = edges().every((edge) => {
    const box = edge.getBoundingClientRect();
    const path = edge.querySelector("path");
    return box.width > 0 && box.height > 0 && path?.getTotalLength() > 0;
  });
  const labelLayer = await until(() => canvas.querySelector(".react-flow__edgelabel-renderer text")?.closest("div"));
  checked.pipeline_outcome_and_limit = labelLayer.textContent.includes("On failure") &&
    labelLayer.textContent.includes("at most 3 times");
  checked.pipeline_labels_above_lines = !canvas.querySelector(".react-flow__edge text") &&
    edges().every((edge) => edge.compareDocumentPosition(labelLayer) & Node.DOCUMENT_POSITION_FOLLOWING);
  checked.pipeline_labels_add_no_tab_stop = [...labelLayer.querySelectorAll("svg")]
    .every((caption) => !caption.querySelector("[tabindex], button, a"));
  checked.pipeline_no_attribution = !canvas.querySelector(".react-flow__attribution, a[href*='reactflow.dev']");
  checked.pipeline_start_words = edges().some((edge) => edge.getAttribute("aria-label")?.includes("When the run starts"));
  checked.pipeline_editable_cards = !!canvas.querySelector(".react-flow__node.draggable, .react-flow__handle.connectable");

  const failureLabel = [...labelLayer.querySelectorAll("svg")].find((label) =>
    label.textContent.includes("On failure"));
  await pipelinePointAt(failureLabel, true);
  const follows = await until(() => document.querySelector("main aside"));
  checked.pipeline_label_selects_connection = follows.textContent.includes("Lint to Fix") &&
    follows.querySelector("input[type=number]")?.value === "3" &&
    follows.querySelector("input[type=radio][value='2']")?.checked &&
    !!labelLayer.querySelector("svg[data-selected]");
  await pipelinePointAt(follows.querySelector("button[aria-label=Close]"), true);
  await until(() => !document.querySelector("main aside"));

  const lint = nodes().find((node) => node.getAttribute("data-id") === "Lint");
  await pipelinePointAt(lint, true);
  const panel = await until(() => document.querySelector("main aside"));
  const script = await until(() => panel.querySelector("textarea"));
  checked.pipeline_script_is_text = script.value === "make lint" && !panel.querySelector("pre b, pre img, pre script");
  script.focus();
  script.dispatchEvent(new KeyboardEvent("keydown", { key: "Delete", bubbles: true }));
  script.dispatchEvent(new KeyboardEvent("keydown", { key: "Backspace", bubbles: true }));
  await new Promise(requestAnimationFrame);
  checked.pipeline_field_delete_keeps_blocks = nodes().length === 5 && edges().length === 5;
  await pipelinePointAt(panel.querySelector("button[aria-label=Close]"), true);
  await until(() => !document.querySelector("main aside"));
  await checkPipelineInsertCancellation(canvas);
  await checkPipelinePanelFocus(canvas);
  await checkPipelineListEscape(canvas);

  report.step = "same pipeline after a new list read";
  await pipelinePointAt(canvas.querySelector("button[aria-label='Zoom in']"), true);
  await pause(300);
  const picture = () => JSON.stringify([
    canvas.querySelector(".react-flow__viewport")?.getAttribute("style"),
    ...nodes().map((node) => [node.getAttribute("data-id"), node.getAttribute("style")]),
  ]);
  const before = picture();
  const read = pipelineReads;
  events.close();
  await until(() => pipelineReads > read);
  await pause(1200);
  checked.pipeline_poll_keeps_picture = picture() === before;
  await checkPipelineAddition(canvas);
}

const pipelineSaves = () => calls.filter(({ path }) => path.endsWith("/SavePipeline"));
const pipelineButton = (prefix) => [...document.querySelectorAll("main button")]
  .find((button) => button.textContent.startsWith(prefix));

async function pipelinePointAt(element, click = true) {
  element.scrollIntoView({ block: "nearest", inline: "nearest" });
  let previous = "";
  try {
    await until(() => {
      if (!element.isConnected) throw new Error("The target was detached before its click");
      const rect = element.getBoundingClientRect();
      const geometry = JSON.stringify([rect.x, rect.y, rect.width, rect.height]);
      const hit = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
      const stable = geometry === previous;
      previous = geometry;
      return stable && (hit === element || element.contains(hit));
    });
  } catch (error) {
    const rect = element.getBoundingClientRect();
    const hit = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
    const label = element.getAttribute("aria-label") || element.textContent.slice(0, 60);
    throw new Error(`${report.step}: ${label}, connected=${element.isConnected}, rect=${JSON.stringify(rect)}, hit=${hit?.tagName}: ${error}`);
  }
  await pointAt(element, click);
}

async function savePipelineFromEditor() {
  const saves = pipelineSaves().length;
  const read = pipelineReads;
  const save = await until(() => buttonNamed(document.querySelector("main"), "Save"));
  await until(() => !save.disabled);
  await pipelinePointAt(save, true);
  await until(() => pipelineSaves().length > saves);
  await until(() => pipelineReads > read && save.disabled && !save.hasAttribute("data-loading"));
  return pipelineSaves().at(-1).body;
}

async function checkPipelineAddition(canvas) {
  report.step = "add a block through What follows";
  const checked = report.interactions;
  const push = canvas.querySelector(".react-flow__node[data-id=Push]");
  await pipelinePointAt(push, true);
  const next = await until(() => document.querySelector("main aside input[aria-label='Add what follows']"));
  await pipelinePointAt(next);
  const bash = await until(() => [...document.querySelectorAll("[role=option]")]
    .find((option) => visible(option) && option.textContent === "Bash"));
  await pipelinePointAt(bash);
  const name = await until(() => {
    const panel = document.querySelector("main aside");
    return panel?.textContent.includes("Bash block") && panel.querySelector("input:not([aria-label])");
  });
  await until(() => document.activeElement === name);
  await input({ text: "Review output" });
  await input({ enter: true });
  const script = await until(() => document.querySelector("main aside textarea"));
  const literal = "printf '<b>literal</b>\\n'";
  await pipelinePointAt(script, true);
  await input({ text: literal });
  await until(() => script.value === literal);
  checked.pipeline_added_by_what_follows = canvas.querySelectorAll(".react-flow__node").length === 6 &&
    !!canvas.querySelector(".react-flow__node[data-id='Review output']") &&
    !buttonNamed(document.querySelector("main"), "Save").disabled;

  report.step = "pipeline poll keeps an unsaved change";
  const read = pipelineReads;
  events.close();
  await until(() => pipelineReads > read);
  await pause(1100);
  checked.pipeline_poll_keeps_draft = script.value === literal &&
    !!canvas.querySelector(".react-flow__node[data-id='Review output']") &&
    !document.querySelector("main").textContent.includes("Changed in another tab");

  report.step = "save pipeline and refresh image use";
  await pipelinePointAt(pipelineButton("Image"), true);
  const image = await until(() => document.querySelector("main aside input[role=combobox]"));
  await pipelinePointAt(image, true);
  image.select();
  await input({ text: "node:22-browser" });
  await input({ key: "Escape" });
  const saved = await savePipelineFromEditor();
  checked.pipeline_saved_whole_document = saved.workDir === "/work/shop" && saved.pipeline.id === "17" &&
    saved.pipeline.image === "node:22-browser" && saved.pipeline.inputs[0].required === true &&
    saved.pipeline.blocks.some((block) => block.name === "Review output" && block.script === literal) &&
    saved.pipeline.connections.some((connection) => connection.from === "Push" && connection.to === "Review output");
  checked.pipeline_save_clears_undo = buttonNamed(document.querySelector("main"), "Undo").disabled &&
    !document.querySelector("main").textContent.includes("Changed in another tab");
  location.hash = "#/environments";
  await until(() => headingText() === "Environments");
  const row = await until(() => [...document.querySelectorAll("main tbody tr")]
    .find((candidate) => candidate.textContent.includes("node:22-browser")));
  checked.pipeline_save_refreshes_used_by = row.textContent.includes("No box") && row.textContent.includes("Checked change");
  checked.pipeline_save_releases_leave_guard = !modal();
  location.hash = "#/projects/%2Fwork%2Fshop/pipelines/17";
  await until(() => headingText() === "Checked change" && document.querySelector("main .react-flow"));
}

async function checkScopedPipelineEdits() {
  report.step = "save a pipeline of an unlisted project";
  const checked = report.interactions;
  location.hash = "#/projects/%2Fwork%2Fgone/pipelines/18";
  await until(() => headingText() === "Unlisted pipeline");
  const inspect = await until(() => document.querySelector("main .react-flow__node[data-id=Inspect]"));
  await pipelinePointAt(inspect, true);
  const script = await until(() => document.querySelector("main aside textarea"));
  await pipelinePointAt(script, true);
  script.select();
  await input({ text: "printf scoped-edited" });
  const saved = await savePipelineFromEditor();
  checked.scoped_pipeline_saved = saved.workDir === "/work/gone" && saved.pipeline.id === "18" &&
    saved.pipeline.image === "python:3" && saved.pipeline.blocks[0].script === "printf scoped-edited";

  report.step = "remove a pipeline of an unlisted project";
  location.hash = "#/projects/%2Fwork%2Fgone/pipelines";
  await until(() => headingText() === "gone");
  const remove = await until(() => document.querySelector("main tbody button[aria-label='Remove Unlisted pipeline']"));
  checked.scoped_pipeline_save_releases_leave_guard = !modal();
  await pipelinePointAt(remove, true);
  const question = await until(modal);
  await until(() => !question.querySelector("button[data-autofocus]")?.disabled);
  const read = pipelineReads;
  const confirm = [...question.querySelectorAll("button")].find((button) => button.textContent.startsWith("Remove"));
  await pause(350);
  await pipelinePointAt(confirm, true);
  await until(() => !modal());
  await pipelinePointAt(document.querySelector("main h1"), true);
  await until(() => pipelineReads > read && !document.querySelector("main tbody")?.textContent.includes("Unlisted pipeline"));
  checked.scoped_pipeline_removed = calls.some(({ path, body }) => path.endsWith("/RemovePipeline") && body.pipelineId === "18");
  checked.scoped_pipeline_remove_refreshes_list = !document.querySelector("main").textContent.includes("Unlisted pipeline");
}
