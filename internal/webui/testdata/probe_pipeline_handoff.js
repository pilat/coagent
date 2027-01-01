/** Opens a drawing and reads its place in every frame in which it is shown. */
async function opensPipelineInPlace(address) {
  const places = new Set();
  location.hash = address;
  for (let shown = 0; shown < 20;) {
    await new Promise(requestAnimationFrame);
    const view = document.querySelector("main .react-flow__viewport");
    if (!view || getComputedStyle(view).clipPath !== "none") continue;
    places.add(view.style.transform);
    shown++;
  }
  return places.size === 1;
}

async function checkScopedPipelineCreation() {
  report.step = "create a hidden-folder pipeline before its scoped refresh answers";
  const project = "#/projects/%2Fwork%2Fgone/pipelines";
  report.interactions.pipeline_opens_in_place = await opensPipelineInPlace(`${project}/new`);
  const start = await until(() => document.querySelector("main .react-flow__node[data-id=':start']"));
  await pipelinePointAt(start);
  await chooseBashWithKeyboard();
  const script = await until(() => document.querySelector("main aside textarea"));
  script.focus();
  await input({ text: "true" });
  await until(() => script.value === "true");
  let release;
  const gate = { folder: "/work/gone", waiting: 0, delivered: 0, promise: new Promise((done) => { release = done; }) };
  scopedPipelineReadGate = gate;
  let gap = false;
  const observer = new MutationObserver(() => {
    const text = document.querySelector("main")?.textContent ?? "";
    gap ||= text.includes("There is no such pipeline") || text.includes("Loading…");
  });
  observer.observe(document.querySelector("main"), { subtree: true, childList: true });
  try {
    await pipelinePointAt(buttonNamed(document.querySelector("main"), "Save"));
    await until(() => !script.isConnected && /\/\d+$/.test(location.hash) && location.hash.startsWith(project) &&
      document.querySelector("main .react-flow__node[data-id=Bash]"));
    await until(() => gate.waiting > 0);
    report.step = "edit the stored pipeline while its first scoped read is held";
    await pipelinePointAt(document.querySelector("main .react-flow__node[data-id=Bash]"));
    const editing = await until(() => document.querySelector("main aside textarea"));
    editing.focus();
    editing.select();
    await input({ text: "printf continued" });
    await until(() => editing.value === "printf continued");
    release();
    scopedPipelineReadGate = null;
    await until(() => gate.delivered === gate.waiting);
    await pause(150);
    report.interactions.scoped_pipeline_creation_has_no_gap = !gap;
    report.interactions.scoped_pipeline_creation_keeps_edits = editing.isConnected &&
      editing.value === "printf continued" && !buttonNamed(document.querySelector("main"), "Save").disabled;
  } finally {
    release();
    scopedPipelineReadGate = null;
    observer.disconnect();
  }
}
