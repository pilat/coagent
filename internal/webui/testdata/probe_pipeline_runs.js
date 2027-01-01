async function checkPipelineRuns() {
  const checked = report.interactions;
  const main = () => document.querySelector("main");
  const open = async (label, scope = main()) => {
    const button = await until(() => buttonNamed(scope, label));
    await pointAt(button, true);
  };
  const drawer = () => [...document.querySelectorAll(".mantine-Drawer-content")].find(visible);
  const callOf = (name) => calls.filter(({ path }) => path.endsWith("/" + name));
  const rowOf = (id) => main()?.querySelector(`tr a[href='#/runs/${id}']`)?.closest("tr");
  const activeSection = () => document.querySelector(".mantine-AppShell-navbar a[data-active]")?.hash;
  const fixOpens = async (run, session, words) => {
    const link = () => main().querySelector(`nav a[href='#/sessions/${session}']`);
    const drawing = () => main().querySelector("[data-fitted] .react-flow__node[data-id=Fix]");
    const conversation = () => until(() => location.hash === `#/sessions/${session}` &&
      document.title.endsWith(`Fix · Checked change ${run} · coagent`) &&
      main().textContent.includes(`Fix wrote an answer in session ${session}.`)).catch((error) => {
      throw new Error(`${error.message}; address: ${location.hash}; title: ${document.title}`);
    });
    location.hash = `#/runs/${run}`;
    report.step = `open Fix from the tree of run #${run}`;
    await until(drawing);
    const fromTree = await until(link);
    const matchingTree = fromTree.textContent.includes("Done") && fromTree.textContent.includes(words);
    await pipelinePointAt(fromTree);
    await conversation();
    const onlyOnce = main().querySelectorAll(`nav a[href='#/sessions/${session}']`).length === 1 &&
      !main().querySelector(`nav a[href^='#/runs/${run}/block/Fix/']`);
    location.hash = `#/runs/${run}`;
    report.step = `open Fix from the drawing of run #${run}`;
    const fromDrawing = await until(drawing);
    const matchingDrawing = fromDrawing.textContent.includes("Done") && fromDrawing.textContent.includes(words);
    await pipelinePointAt(fromDrawing);
    await conversation();
    return matchingTree && matchingDrawing && onlyOnce && activeSection() === "#/runs";
  };

  report.step = "open a run from its row";
  location.hash = "#/runs";
  const row = await until(() => rowOf(201));
  const rowStop = row.querySelector("button[aria-label=Stop]");
  const top = row.getBoundingClientRect().top;
  await pointAt(rowStop, true);
  await until(() => document.querySelector("[role=tooltip]")?.textContent.includes("Stop refused"));
  checked.stop_stays_in_row = callOf("StopRun").at(-1)?.body.runId === "201" && row.getBoundingClientRect().top === top;
  await pointAt(row.querySelector("a[href='#/runs/201']:not([aria-hidden=true])"), true);
  const lint = await until(() => main().querySelector(".react-flow__node[data-id=Lint]"));
  checked.drawing_and_title = lint.textContent.includes("2nd time") &&
    document.title === "Checked change 201 · coagent" && !main().querySelector(".react-flow__attribution");
  const drawing = main().querySelector(".react-flow__viewport");
  const picture = drawing.style.transform;
  const read = callOf("GetRun").length;
  await until(() => callOf("GetRun").length > read);
  checked.poll_keeps_picture = picture === drawing.style.transform;

  report.step = "read the inputs popover";
  const inputsButton = buttonNamed(main(), "Inputs");
  const image = [...main().querySelectorAll("code")].find((item) => item.textContent === "node:22");
  checked.inputs_follow_image = !!image && Math.abs(
    inputsButton.getBoundingClientRect().left - image.getBoundingClientRect().right - 20,
  ) <= 2;
  await open("Inputs");
  const blank = await until(() => document.querySelector(".mantine-Popover-dropdown [data-empty]"));
  const inputScroll = blank.parentElement.parentElement;
  const style = getComputedStyle(inputScroll);
  const given = [...inputScroll.children].map((input) => input.lastElementChild).find((value) => value !== blank);
  checked.inputs_distinguish_empty = blank.textContent === "Empty" &&
    given?.textContent === "the first line\nand the second" && getComputedStyle(blank).color !== getComputedStyle(given).color;
  checked.inputs_have_padding_and_scroll = parseFloat(style.paddingTop) >= 12 &&
    parseFloat(style.paddingLeft) >= 14 && style.overflowY === "auto" && style.maxHeight !== "none";
  await open("Inputs");
  await until(() => !document.querySelector(".mantine-Popover-dropdown [data-empty]"));

  report.step = "read command output and an earlier round";
  await pointAt(lint, true);
  const output = await until(() => main().querySelector("[aria-label=Output] pre"));
  checked.literal_output_fits = output.textContent.includes("<em>literal</em>") &&
    output.textContent.length > 250 * 1024 && output.textContent.length <= 262144 &&
    !output.textContent.includes("partial line") && !output.querySelector("em") &&
    document.documentElement.scrollWidth <= innerWidth;
  checked.command_title = document.title === "Lint · Checked change 201 · coagent" && main().textContent.includes("make lint");
  const earlier = await until(() => main().querySelector("nav a[href='#/runs/201/block/Lint/1']"));
  await pointAt(earlier, true);
  await until(() => callOf("GetBlockOutput").at(-1)?.body.executionId === "104");
  checked.earlier_round = location.hash === "#/runs/201/block/Lint/1";

  report.step = "open the AI block conversation";
  const ai = await until(() => main().querySelector("nav a[href='#/sessions/7']"));
  await pointAt(ai, true);
  await until(() => document.title === "Implement · Checked change 201 · coagent");
  checked.block_conversation = location.hash === "#/sessions/7" &&
    main().textContent.includes("This block has ended.") && !!main().querySelector("textarea[aria-label=Message]");
  changedRun = { id: "7", runId: "201", state: "RUNTIME_STATE_RUNNING", turnOver: false };
  event({ sessionId: "7", type: "SESSION_EVENT_TYPE_ACTIVITY" });
  const stopAI = await until(() => buttonNamed(main(), "Stop this AI"));
  const title = await until(() => main().querySelector('h2[title="Implement"]'));
  const figures = await until(() => [...main().querySelectorAll('span')].find(
    (span) => span.firstChild?.nodeValue === "Tokens out",
  ));
  const stopAt = stopAI.getBoundingClientRect();
  const titleAt = title.getBoundingClientRect();
  checked.ai_stop_on_title_row_above_figures_without_menu =
    !main().querySelector('button[aria-label="Actions on the session"]') &&
    Math.abs(stopAt.y + stopAt.height / 2 - titleAt.y - titleAt.height / 2) <= 1 &&
    figures.getBoundingClientRect().top > stopAt.bottom;
  await pointAt(stopAI);
  await until(() => [...document.querySelectorAll("[role=tooltip]")].some(
    (tip) => tip.textContent === "Stop this AI. The session stays open.",
  ));
  await pointAt(stopAI, true);
  await until(() => callOf("StopSession").length === 1);
  checked.ai_stop_targets_only_its_session = callOf("StopSession")[0].body.sessionId === "7" &&
    callOf("StopRun").length === 1;
  changedRun = null;
  event({ sessionId: "7", type: "SESSION_EVENT_TYPE_ACTIVITY" });

  report.step = "open Fix from the tree and drawing while Lint runs again";
  checked.fix_while_lint_runs = await fixOpens(201, 41, "5m · earlier");
  report.step = "mark Runs on a stored block conversation opened directly";
  location.hash = "#/sessions/43";
  await until(() => document.title === "Fix · Checked change 202 · coagent");
  checked.stored_block_conversation_marks_runs = activeSection() === "#/runs";
  report.step = "open Fix from the tree and drawing after the limit";
  checked.fix_after_limit = await fixOpens(202, 44, "8m · 3rd time, earlier");
  report.step = "open Fix from the tree and drawing after success";
  checked.fix_after_success = await fixOpens(200, 45, "5m · earlier");

  report.step = "distinguish a missing address from a read error";
  location.hash = "#/runs/201/process/server-1";
  await until(() => main().querySelector(".react-flow__node[data-id=Lint]"));
  checked.pipeline_legacy_detail_opens_run = activeSection() === "#/runs";
  location.hash = "#/runs/298";
  await until(() => main().textContent.includes("There is no run or session #298."));
  location.hash = "#/runs/299";
  await until(() => main().textContent.includes("Read interrupted"));
  checked.retry_on_failure = !main().textContent.includes("There is no run or session") && !!buttonNamed(main(), "Try again");
  report.step = "show final conversation read errors and retry";
  failSessionRead = "deadline_exceeded";
  location.hash = "#/sessions/297";
  await until(() => main().textContent.includes("Cannot read the conversation: Conversation read interrupted"));
  failSessionRead = "internal";
  await open("Try again");
  await until(() => main().textContent.includes("Cannot load the conversation: Conversation read failed. Trying again…"));
  failSessionRead = "";
  await until(() => main().querySelector("nav")?.textContent.includes("Conversation"));
  checked.retries_final_conversation_errors = !main().textContent.includes("There is no session");

  report.step = "read and continue a failed run";
  location.hash = "#/runs/202";
  await until(() => main().textContent.includes("Lint failed 4 times. Fix may follow it at most 3 times."));
  const caption = (text) => [...main().querySelectorAll("div")].find((item) =>
    item.lastChild?.nodeType === Node.TEXT_NODE && item.lastChild.textContent.includes(text),
  );
  const lines = innerWidth >= 1200 ? 1 : 2;
  const fits = (item) => !!item && item.clientHeight > 0 &&
    item.clientHeight <= lines * parseFloat(getComputedStyle(item).lineHeight) + 1 && item.scrollWidth <= item.clientWidth;
  const againWords = "Goes on in this run, with the pipeline it started with. Limits start afresh.";
  checked.failure_actions_have_room = fits(caption(againWords)) && fits(caption("Starts a new run with these inputs."));
  const failedLint = await until(() => main().querySelector("[data-fitted] .react-flow__node[data-id=Lint]"));
  checked.drawing_names_state_and_round = failedLint.getAttribute("aria-label") === "Lint, Bash, Failed, 3m · 4th time";
  await pointAt(failedLint, true);
  const resumeScript = await until(() => buttonNamed(main(), "Continue from Lint"));
  const exit = [...main().querySelectorAll("span")].find((span) => span.firstChild?.nodeValue === "Exit status");
  const lintTitle = [...main().querySelectorAll("h2")].find((title) => title.textContent === "Lint");
  checked.block_explains_continue_in_tooltip = resumeScript.title === `Continue from Lint. ${againWords}` && !caption(againWords);
  const centerY = (element) => {
    const { top, height } = element.getBoundingClientRect();
    return top + height / 2;
  };
  const commandRowsFit = (title, figures, action) => {
    const grid = title.parentElement.parentElement;
    const container = getComputedStyle(grid).containerType === "inline-size" ? grid : grid.parentElement;
    const style = getComputedStyle(container);
    const inner = container.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    const actionAtRight = Math.abs(action.getBoundingClientRect().right - grid.getBoundingClientRect().right) <= 1;
    return actionAtRight && Math.abs(centerY(figures) - centerY(action)) <= 2 &&
      (inner >= 720 ? Math.abs(centerY(figures) - centerY(title)) <= 2 : centerY(figures) > centerY(title));
  };
  const shortLabel = resumeScript.querySelector(".mantine-Button-label > span");
  checked.command_head_uses_available_width = !!exit && !!lintTitle && commandRowsFit(lintTitle, exit, resumeScript) &&
    !!shortLabel && shortLabel.scrollWidth === shortLabel.clientWidth;
  location.hash = "#/runs/202";
  await open("Run the pipeline as it is now");
  const copied = await until(drawer);
  checked.run_again_draft = copied.querySelector("textarea")?.value === "the first line\nand the second";
  await open("Cancel", copied);
  await until(() => !drawer());
  const resume = await until(() => buttonNamed(main(), "Continue from Lint"));
  await pointAt(resume, true);
  await until(() => !buttonNamed(main(), "Continue from Lint"));
  checked.continues_same_run = callOf("RunAgain").length === 1 && callOf("RunAgain")[0].body.block === "Lint" &&
    callOf("RunAgain")[0].body.runId === "202" && location.hash === "#/runs/202";
  report.step = "open Fix after Continue from Lint";
  checked.fix_after_continuing = await fixOpens(202, 44, "8m · 3rd time, earlier");

  report.step = "fit a long failed command head with and without actions";
  const command = "Regenerate the search index and check it";
  const longBlock = `#/runs/199/block/${encodeURIComponent(command)}`;
  const commandTitle = () => [...main().querySelectorAll("h2")].find((title) => title.textContent === command);
  const noOverlap = (title) => {
    const grid = title.parentElement.parentElement;
    const rects = [...grid.children].flatMap((group) => [...group.children]).map((element) => element.getBoundingClientRect());
    const bounds = grid.getBoundingClientRect();
    return title.getBoundingClientRect().width >= 80 && rects.every((a, index) =>
      a.left >= bounds.left - 1 && a.right <= bounds.right + 1 &&
      rects.slice(index + 1).every((b) => a.right <= b.left || b.right <= a.left || a.bottom <= b.top || b.bottom <= a.top),
    );
  };
  location.hash = longBlock;
  const longTitle = await until(commandTitle);
  await document.fonts.ready;
  const label = `Continue from ${command}`;
  const resumeLong = buttonNamed(main(), label);
  const head = longTitle.parentElement.parentElement;
  const longExit = [...head.querySelectorAll("span")].find((span) => span.textContent === "Exit status137");
  const labelText = resumeLong?.querySelector(".mantine-Button-label > span");
  checked.long_command_head_fits = command.length === 40 && !!longExit && !!resumeLong &&
    head.textContent.includes("3rd time") && head.textContent.includes("Failed") &&
    commandRowsFit(longTitle, longExit, resumeLong) && noOverlap(longTitle) &&
    resumeLong.getBoundingClientRect().width === 240 && resumeLong.title.includes(label) &&
    !!labelText && getComputedStyle(labelText).textOverflow === "ellipsis" && labelText.scrollWidth > labelText.clientWidth;
  location.hash = longBlock + "/2";
  const earlierTitle = await until(() => commandTitle() && !buttonNamed(main(), label) && commandTitle());
  checked.long_command_head_without_actions_fits = noOverlap(earlierTitle);

  const checkRemoval = await checkRunLaunch({ checked, open, drawer, callOf });

  report.step = "stop a block whose AI is resting";
  const parked = await until(() => main().querySelector("nav a[href='#/sessions/204']"));
  event({ sessionId: "204", type: "SESSION_EVENT_TYPE_ACTIVITY" });
  await pointAt(parked, true);
  await until(() => buttonNamed(main(), "Stop this AI"));
  checked.stop_available_for_resting_ai = activeSection() === "#/runs";

  report.step = "read a stopped run in its held row";
  location.hash = "#/runs";
  const runningFilter = await until(() => main().querySelector("input[value=running]"));
  await pointAt(runningFilter.labels[0], true);
  await until(() => runningFilter.checked);
  const target = await until(() => rowOf(203)?.querySelector("button[aria-label=Stop]"));
  const beforeStopRead = callOf("GetRun").filter(({ body }) => body.runId === "203").length;
  await pointAt(target, true);
  const stopped = await until(() => rowOf(203)?.textContent.includes("Stopped") && rowOf(203));
  checked.held_row_shows_stopped_run = callOf("StopRun").at(-1).body.runId === "203" &&
    callOf("GetRun").filter(({ body }) => body.runId === "203").length === beforeStopRead + 1 &&
    !stopped.querySelector("button[aria-label=Stop]");

  for (const [name, path] of [["all", "#/pipelines"], ["project", "#/projects/%2Fwork%2Fshop/pipelines"]]) {
    report.step = `start from a pipeline row on the ${name} list`;
    location.hash = path;
    await until(() => headingText() === (name === "all" ? "Pipelines" : "shop"));
    const run = await until(() => main().querySelector('button[aria-label="Run Checked change"]'));
    const cells = [...run.closest("tr").cells];
    const last = cells.find((cell) => cell.textContent.includes("Succeeded"));
    const next = cells.find((cell) => cell.textContent.includes("your time"));
    const lastLink = last?.querySelector("a[href='#/runs/200']");
    checked[`last_run_has_room_on_${name}_list`] = !!lastLink && !!next &&
      lastLink.getBoundingClientRect().right + 4 <= next.firstElementChild.getBoundingClientRect().left;
    await pointAt(run, true);
    const fixed = await until(drawer);
    checked[`run_from_${name}_pipeline_row`] = fixed.textContent.includes("Run Checked change") &&
      !fixed.querySelector("input.mantine-Select-input") && !!fixed.querySelector("textarea");
    await open("Cancel", fixed);
    await until(() => !drawer());
  }

  await checkRemoval();
  report.step = "complete";
}
