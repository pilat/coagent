// Runs before the client: signs it in, opens the New run dialog and writes what the browser did into the page.
const blocked = [];
document.addEventListener("securitypolicyviolation", (e) => blocked.push(`${e.effectiveDirective} ${e.blockedURI}`));
localStorage.setItem("coagent.token", "probe");

const visible = (el) => !!el && el.getBoundingClientRect().height > 0;
const pause = (ms) => new Promise((done) => setTimeout(done, ms));
const until = async (find) => {
  for (let i = 0; i < 60; i++) {
    const found = find();
    if (found) return found;
    await pause(50);
  }
  return null;
};

window.addEventListener("load", async () => {
  const button = await until(() => [...document.querySelectorAll("button")].find((b) => b.textContent === "New run"));
  button?.click();
  const dialog = await until(() => [...document.querySelectorAll("[role=dialog]")].find(visible));
  const task = dialog?.querySelector("textarea");
  if (task) {
    // React reads a change only when the value is set past its own setter.
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value").set.call(task, "keep me");
    task.dispatchEvent(new Event("input", { bubbles: true }));
    await pause(100);
    dialog.querySelector("button[type=submit]").click();
  }
  const refusal = await until(() => dialog?.querySelector("[role=alert]"));
  const shown = visible(dialog);
  const refused = visible(refusal);
  const kept = task?.value ?? "";
  const navbar = document.querySelector(".mantine-AppShell-navbar");
  const main = document.querySelector(".mantine-AppShell-main");
  const report = {
    blocked,
    inline_ran: window.inlineRan === true,
    navbar_width: navbar?.getBoundingClientRect().width ?? 0,
    main_padding: main ? parseFloat(getComputedStyle(main).paddingLeft) : 0,
    dialog_shown: shown,
    refusal_shown: refused,
    kept_text: kept,
    conversation_fits: false,
  };
  location.hash = "#/runs/7";
  const composer = await until(() => document.querySelector(".cp"));
  await pause(200);
  report.conversation_fits =
    visible(composer) &&
    composer.getBoundingClientRect().bottom <= innerHeight &&
    document.documentElement.scrollHeight <= innerHeight;
  const out = document.createElement("pre");
  out.id = "probe";
  out.textContent = JSON.stringify(report);
  document.body.append(out);
});
