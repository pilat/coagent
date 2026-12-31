async function checkPipeline() {
  report.step = "pipeline drawing";
  const checked = report.interactions;
  const canvas = await until(() => document.querySelector("main .react-flow"));
  const nodes = () => [...canvas.querySelectorAll(".react-flow__node")];
  const edges = () => [...canvas.querySelectorAll(".react-flow__edge")];
  const names = ["Implement", "Lint", "Push", "Fix"];
  await until(() => nodes().length === 5 && edges().length === 5);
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
  checked.pipeline_labels_add_no_tab_stop = !labelLayer.querySelector("[tabindex], button, a");
  checked.pipeline_no_attribution = !canvas.querySelector(".react-flow__attribution, a[href*='reactflow.dev']");
  checked.pipeline_start_words = edges().some((edge) => edge.getAttribute("aria-label")?.includes("When the run starts"));
  checked.pipeline_read_only = !canvas.querySelector(".react-flow__node.draggable, .react-flow__handle.connectable");

  const failureLabel = [...labelLayer.querySelectorAll("svg")].find((label) =>
    label.textContent.includes("On failure"));
  await pointAt(failureLabel, true);
  const follows = await until(() => document.querySelector("main aside"));
  checked.pipeline_label_selects_connection = follows.textContent.includes("Lint to Fix") &&
    follows.textContent.includes("On failure, at most 3 times") &&
    !!labelLayer.querySelector("svg[data-selected]");
  await pointAt(follows.querySelector("button[aria-label=Close]"), true);
  await until(() => !document.querySelector("main aside"));

  const lint = nodes().find((node) => node.getAttribute("data-id") === "Lint");
  await pointAt(lint, true);
  const panel = await until(() => document.querySelector("main aside"));
  checked.pipeline_script_is_text = panel.textContent.includes("make lint") && !panel.querySelector("textarea, input");
  lint.focus();
  lint.dispatchEvent(new KeyboardEvent("keydown", { key: "Delete", bubbles: true }));
  lint.dispatchEvent(new KeyboardEvent("keydown", { key: "Backspace", bubbles: true }));
  await new Promise(requestAnimationFrame);
  checked.pipeline_delete_disabled = nodes().length === 5 && edges().length === 5;
  await pointAt(panel.querySelector("button[aria-label=Close]"), true);
  await until(() => !document.querySelector("main aside"));

  report.step = "same pipeline after a new list read";
  await pointAt(canvas.querySelector("button[aria-label='Zoom in']"), true);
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
}
