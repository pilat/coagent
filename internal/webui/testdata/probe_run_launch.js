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
  const project = await until(projectField);
  await pointAt(project, true);
  const shop = await until(() => [...document.querySelectorAll("[role=option]")].find(
    (option) => visible(option) && option.textContent === "shop · /work/shop",
  ));
  await pointAt(shop, true);
  const pipeline = await until(() => field(1));
  await pointAt(pipeline, true);
  const pick = await until(() => [...document.querySelectorAll("[role=option]")].find(
    (option) => visible(option) && option.textContent === "Checked change",
  ));
  await pointAt(pick, true);
  const task = await until(() => drawer()?.querySelector("textarea"));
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

  const pickProject = async (label) => {
    const project = await until(projectField);
    await pointAt(project, true);
    project.select();
    await input({ text: label.split(" · ")[0] });
    const option = await until(() => [...document.querySelectorAll("[role=option]")].find(
      (candidate) => visible(candidate) && candidate.textContent === label,
    ));
    await pointAt(option, true);
  };
  report.step = "switch from several pipelines to one and back";
  await pickProject("notes · /work/notes");
  await until(() => drawer()?.textContent.includes("Run Notes check") && drawer()?.querySelector("textarea"));
  await pickProject("shop · /work/shop");
  const freshPicker = await until(() => field(1));
  checked.project_switch_empties_pipeline_picker = freshPicker.value === "" && start().disabled;
  await pointAt(freshPicker, true);
  await pointAt(await until(() => [...document.querySelectorAll("[role=option]")].find(
    (candidate) => visible(candidate) && candidate.textContent === "Checked change",
  )), true);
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
  await pointAt(start(), true);
  await until(() => drawer().textContent.includes("The pipeline changed"));
  checked.reviews_changed_inputs = drawer().textContent.includes("Changed in another tab") && callOf("StartRun").length === 0;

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
