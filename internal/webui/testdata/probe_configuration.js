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
