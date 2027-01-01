function checkDormantChat(id) {
  const boxReads = calls.filter(({ path, body }) => body.sessionId === id &&
    /\/(GetSessionStatus|ListCommands|ListSubagents|ListBackgroundProcesses|GetBackgroundProcessOutput|SendInput)$/.test(path));
  if (boxReads.length) throw new Error(`The untouched chat called ${boxReads.map(({ path }) => path.split("/").at(-1)).join(", ")}`);
  return true;
}

async function checkProjectChat(checked, clear = false) {
  report.step = "open the project's Chat tab";
  location.hash = "#/projects/%2Fwork%2Fshop/pipelines";
  const chat = await until(() => document.querySelector("main a[role=tab][href$='/chat']"));
  chat.click();
  const message = await until(() => document.querySelector("main textarea[aria-label=Message]"));
  checked.chat_opens_in_project = location.hash === "#/projects/%2Fwork%2Fshop/chat" &&
    calls.some(({ path, body }) => path.endsWith("/OpenProjectChat") && body.workDir === "/work/shop");
  checked.chat_stays_inside_page = message.getBoundingClientRect().bottom <= innerHeight;
  const suggestion = await until(() => [...document.querySelectorAll("main button")].find((item) =>
    item.textContent.startsWith("Change “Checked change”")));
  suggestion.click();
  checked.chat_suggestion_fills_composer = !!await until(() => message.value === "Change “Checked change” so that ");
  checked.chat_starts_no_agent = checkDormantChat("71");
  const projectChat = "#/projects/%2Fwork%2Fshop/chat";
  const process = projectChat + "/71/process/server-1";
  location.hash = "#/sessions/71";
  checked.chat_replaces_its_session_address = !!await until(() => location.hash === projectChat);
  chatHasReply = true;
  location.hash = "#/projects/%2Fwork%2Fshop/pipelines";
  await until(() => !document.querySelector("main textarea[aria-label=Message]"));
  location.hash = process;
  const output = await until(() => document.querySelector("main [aria-label=Output] pre"));
  const head = await until(() => document.querySelector('main [class*="_chatHead_"]'));
  const bounds = head.getBoundingClientRect();
  checked.chat_head_above_views = bounds.bottom <= output.getBoundingClientRect().top &&
    head.firstElementChild.getBoundingClientRect().left - bounds.left >= 16;
  if (clear) {
    report.step = "reconnect while reading a chat's process";
    const tail = await until(() => chatTails.get("71"));
    tail.error(new Error("Chat connection lost"));
    await until(() => chatTails.get("71") !== tail);
    checked.chat_keeps_pane_and_head_on_reconnect = output.isConnected && head.isConnected &&
      location.hash === process;
    await checkChatReplacement(checked, projectChat, process);
  } else {
    chatHasReply = false;
    event({ sessionId: "71", type: "SESSION_EVENT_TYPE_ACTIVITY" });
  }
  location.hash = "#/sessions";
  const sessionRow = (id) => document.querySelector(`main tbody a[href='#/sessions/${id}']`);
  await until(() => sessionRow(7));
  checked.chat_stays_out_of_sessions = !sessionRow(clear ? 74 : 71);
  if (clear) await checkChatUndoStrip(checked);
}

async function checkChatReplacement(checked, address, process) {
  report.step = "return to Conversation, clear, then go back";
  const conversation = await until(() => document.querySelector("main [aria-label='Above in the session'] a"));
  conversation.click();
  await until(() => location.hash === address && !document.querySelector("main [aria-label=Output]"));
  const tail = await until(() => chatTails.get("71"));
  const places = history.length;
  chatCleared = true;
  tail.enqueue(connectFrame({ output: chatReplacement }));
  event({ sessionId: "71", type: "SESSION_EVENT_TYPE_ACTIVITY" });
  await until(() => document.querySelector('main textarea[data-run-composer="74"]') &&
    document.querySelector("main h2")?.textContent.includes("Ask for a pipeline"));
  const back = new Promise((resolve) => window.addEventListener("popstate", () => resolve(location.hash), { once: true }));
  history.back();
  const visited = await Promise.race([back, pause(2000).then(() => { throw new Error("Chat did not go back"); })]);
  await until(() => location.hash === address && !document.querySelector("main [aria-label=Output]"));
  checked.chat_replaces_its_cleared_pane = visited === process && history.length === places;
  checked.chat_replacement_stays_dormant = checkDormantChat("74");
  report.step = "check the cleared chat's unread count";
  const projects = await until(() => document.querySelector(".mantine-AppShell-navbar a[href='#/projects']"));
  checked.chat_replacement_needs_no_attention = !!await until(() =>
    localStorage.getItem("coagent.seen.74") === chatClearNotice.id && !projects.querySelector('[title$="need you"], [title$="needs you"]'));
}

async function checkChatUndoStrip(checked) {
  report.step = "read the reason the chat's Undo is disabled";
  location.hash = "#/projects/%2Fwork%2Fshop/pipelines/17";
  const undo = await until(() => buttonNamed(document.querySelector("main"), "Undo: back to your last save"));
  const name = document.querySelector("main h1 input");
  await pointAt(name, true);
  name.select();
  await input({ text: "A draft name" });
  await input({ enter: true });
  const reason = await until(() => [...undo.parentElement.children].find((item) =>
    item.textContent === "Save or discard your changes first"));
  const bounds = undo.getBoundingClientRect();
  const hint = reason.getBoundingClientRect();
  checked.chat_undo_explains_dirty_draft_on_one_line = undo.disabled && visible(reason) &&
    hint.left >= bounds.right && hint.top < bounds.bottom && hint.right <= innerWidth;
}
