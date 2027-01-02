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
  const cancel = await until(() => !question.textContent.includes("Checking what is working") &&
    !question.getAnimations({ subtree: true }).some((animation) => animation.playState === "running") &&
    buttonNamed(question, "Cancel"));
  await pointAt(cancel, true);
  await until(() => !modal());

  report.step = "offer to copy a container id";
  const menuSelector = "main button[aria-label='Actions on the box of shop']";
  const menu = document.querySelector(menuSelector);
  const copy = menu.closest("tr").querySelector("button[aria-label='Copy container ID']");
  await pointAt(copy.parentElement.querySelector("code"));
  report.interactions.container_id_offers_its_copy = getComputedStyle(copy).opacity === "1";
  await pointAt(document.querySelector("main h1"));

  report.step = "stop a running box";
  const stopSelector = "main button[aria-label='Stop the box of shop']";
  const before = document.querySelector(menuSelector).getBoundingClientRect();
  await pointAt(await until(() => document.querySelector(stopSelector)), true);
  const stop = await until(modal);
  const confirm = await until(() => {
    const button = buttonNamed(stop, "Stop box");
    return button && !button.disabled &&
      !stop.getAnimations({ subtree: true }).some((animation) => animation.playState === "running") && button;
  });
  const ends = [...stop.querySelectorAll("div")].find((label) => label.textContent === "Ends now");
  const namesRun = ends?.nextElementSibling?.textContent.includes("Checked change");
  await pointAt(confirm, true);
  await until(() => !modal() && !document.querySelector(stopSelector));
  const after = document.querySelector(menuSelector).getBoundingClientRect();
  const sent = calls.filter(({ path }) => path.endsWith("/StopBox"));
  report.interactions.stop_box_ends_named_work = namesRun === true && sent.length === 1 &&
    JSON.stringify(sent[0].body) === JSON.stringify({ workDir: "/work/shop" }) &&
    Math.abs(before.x - after.x) < 0.5 && Math.abs(before.y - after.y) < 0.5;

  report.step = "start the stopped box again";
  const started = await send("/probe-start-shop-box", { method: "POST" });
  if (!started.ok) throw new Error(`Could not start the shop box: ${started.status}`);
  await until(() => document.querySelector(`${stopSelector}:enabled`));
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
