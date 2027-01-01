async function pickRunOption(field, label, search = label) {
  await pipelinePointAt(field);
  field.select();
  await input({ text: search });
  const option = await until(() => {
    if (field.value !== search) return;
    const list = document.getElementById(field.getAttribute("aria-controls"));
    if (!list) return;
    const options = [...list.querySelectorAll("[role=option]")].filter(visible);
    if (options.every((item) => item.textContent.toLowerCase().includes(search.toLowerCase()))) {
      return options.find((item) => item.textContent === label);
    }
  });
  await pipelinePointAt(option);
}

async function checkRunLaunch({ checked, open, drawer, callOf }) {
  const request = async (method, body) => send("/coagent.v1.PipelineService/" + method, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  }).then((response) => response.json());
  const stored = await request("ListPipelines", { workDir: "/work/shop" });
  const shown = stored.pipelines.find(({ id }) => id === "17");
  const { pipeline: notes } = await request("SavePipeline", {
    workDir: "/work/notes",
    pipeline: { ...shown, id: "0", name: "Notes check" },
  });
  const firstRead = pipelineReads;
  events.close();
  await until(() => pipelineReads > firstRead);
  report.step = "start a run with the inputs shown";
  location.hash = "#/runs";
  await open("New run");
  const field = (index) => {
    const form = drawer();
    if (form && !form.getAnimations().some((animation) => animation.playState === "running")) {
      return form.querySelectorAll("input.mantine-Select-input")[index];
    }
  };
  const projectField = () => field(0);
  const pickProject = async (label) => {
    await pickRunOption(await until(projectField), label, label.split(" · ")[0]);
  };
  report.step = "edit the project without pipelines and cancel once";
  await pickProject("Encoded folder · /work/100% #проект");
  await until(() => drawer()?.textContent.includes("has no pipeline yet"));
  const emptyProject = projectField();
  await pipelinePointAt(emptyProject);
  emptyProject.select();
  await input({ text: "shop" });
  checked.empty_project_keeps_field = projectField() === emptyProject &&
    document.activeElement === emptyProject && emptyProject.value === "shop";
  const garbled = await until(projectField);
  await pipelinePointAt(garbled);
  garbled.select();
  await input({ text: "unmatched folder" });
  const cancel = buttonNamed(drawer(), "Cancel");
  if (cancel) await pipelinePointAt(cancel);
  try {
    await until(() => !drawer());
    checked.one_cancel_closes_after_blur = true;
  } catch (error) {
    checked.one_cancel_closes_after_blur = false;
    await pipelinePointAt(drawer().querySelector(".mantine-Drawer-close"));
    await until(() => !drawer());
  }
  report.step = "start a run with the inputs shown";
  await open("New run");
  await pickProject("shop · /work/shop");
  await pickRunOption(await until(() => field(1)), "Checked change");
  const task = await until(() => drawer()?.querySelector("textarea"));
  checked.run_title_names_project = drawer().querySelector(".mantine-Drawer-title").textContent === "Run Checked change in shop";
  checked.pipeline_pick_focuses_first_input = document.activeElement === task;
  const start = () => buttonNamed(drawer(), "Start");
  checked.required_input = start().disabled;
  enter(task, "start here\nKeep this line");
  await until(() => !start().disabled);
  report.step = "keep Start off for unpicked project text";
  const currentProject = projectField();
  await pointAt(currentProject, true);
  currentProject.select();
  await input({ text: "unmatched folder" });
  await until(() => start().disabled);
  await input({ enter: true });
  checked.unmatched_project_cannot_start = callOf("StartRun").length === 0;

  report.step = "switch from several pipelines to one and back";
  try {
    await pickProject("notes · /work/notes");
    await until(() => drawer()?.textContent.includes("Run Notes check") && drawer()?.querySelector("textarea"));
    await pickProject("shop · /work/shop");
    const freshPicker = await until(() => field(1));
    checked.project_switch_empties_pipeline_picker = freshPicker.value === "" && start().disabled;
    await pickRunOption(freshPicker, "Checked change");
  } catch (error) {
    const panel = drawer();
    const value = panel?.querySelector("input.mantine-Select-input")?.value;
    throw new Error(`${error.message}; Project field: ${JSON.stringify(value ?? null)}; drawer: ${JSON.stringify(panel?.textContent ?? null)}`);
  }
  enter(await until(() => drawer()?.querySelector("textarea")), "start here\nKeep this line");
  await until(() => !start().disabled);

  report.step = "detect a pipeline changed in another tab after the list refreshes";
  const latest = (await request("SavePipeline", {
    workDir: "/work/shop",
    pipeline: { ...shown, inputs: [{ ...shown.inputs[0], help: "Changed in another tab" }] },
  })).pipeline;
  const before = pipelineReads;
  events.close();
  await until(() => pipelineReads > before);
  checked.form_keeps_shown_pipeline = !drawer().textContent.includes("Changed in another tab");
  report.step = "a double click cannot start a changed pipeline";
  const startButton = start();
  await pipelinePointAt(startButton, false);
  const { x, y, width, height } = startButton.getBoundingClientRect();
  const click = { x: x + width / 2, y: y + height / 2, click: true };
  await input(click);
  await until(() => drawer().textContent.includes("The pipeline changed"));
  checked.reviews_changed_inputs = drawer().textContent.includes("Changed in another tab") && callOf("StartRun").length === 0;
  const waitingForReview = startButton.disabled && !startButton.hasAttribute("data-loading");
  await input({ ...click, clickCount: 2 });
  checked.double_click_does_not_start_changed_pipeline = waitingForReview && callOf("StartRun").length === 0;
  if (!checked.double_click_does_not_start_changed_pipeline) {
    throw new Error("Start can still submit without reviewing the changed pipeline");
  }
  await pipelinePointAt(await until(() => buttonNamed(drawer(), "Use this pipeline")));

  report.step = "repeat the exact start after losing the answer";
  loseStartReply = true;
  await pointAt(start(), true);
  await until(() => drawer().textContent.includes("Start reply lost"));
  await request("SavePipeline", {
    workDir: "/work/shop",
    pipeline: { ...latest, inputs: shown.inputs },
  });
  await pointAt(start(), true);
  await until(() => location.hash === "#/runs/203");
  await until(() => headingText() === "start here");
  checked.starts_the_inputs_shown = callOf("StartRun").length === 2 &&
    callOf("StartRun")[0].body.pipelineId === "17" &&
    callOf("StartRun")[0].body.inputs.task === "start here\nKeep this line" &&
    !!callOf("StartRun")[0].body.idempotencyKey;
  checked.repeats_exact_start = JSON.stringify(callOf("StartRun")[0].body) === JSON.stringify(callOf("StartRun")[1].body);

  return async () => {
    report.step = "show the first pipeline offers after the only pipeline is removed";
    location.hash = "#/projects/%2Fwork%2Fnotes";
    await until(() => headingText() === "notes");
    await open("New run");
    const start = () => buttonNamed(drawer(), "Start");
    enter(await until(() => drawer()?.querySelector("textarea")), "Review the notes");
    await until(() => !start().disabled);
    await request("RemovePipeline", { pipelineId: notes.id });
    await pointAt(start(), true);
    await until(() => drawer()?.textContent.includes("Blank pipeline"));
    checked.removed_only_pipeline_shows_offers = drawer().textContent.includes("Implement, check, push") && !start();
  };
}
