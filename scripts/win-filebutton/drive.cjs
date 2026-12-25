// Drives Linker Preview's WebView2 over CDP on a Windows runner: opens the
// import dialog and presses "Choose a configuration file". First with
// Playwright watching for the file chooser (does the page ask for one?),
// then without, so the native Open dialog can appear (check.ps1 looks).
const { chromium } = require("playwright-core");
const fs = require("fs");
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
(async () => {
  let browser;
  for (let i = 0; i < 90 && !browser; i++) {
    try { browser = await chromium.connectOverCDP("http://127.0.0.1:9222"); } catch { await sleep(1000); }
  }
  if (!browser) throw new Error("no CDP on 9222");
  let page;
  for (let i = 0; i < 60 && !page; i++) {
    page = browser.contexts().flatMap((c) => c.pages()).find((p) => p.url().startsWith("http"));
    if (!page) await sleep(1000);
  }
  console.log("page:", page.url());
  await page.evaluate(() => { localStorage.setItem("linker.onboarding", "done"); localStorage.setItem("linker.lang", "en"); location.hash = "locations"; });
  await page.reload();
  await sleep(4000);
  await page.screenshot({ path: "shots/1-locations.png" });
  await page.getByRole("button", { name: "Add", exact: true }).first().click();
  const button = page.getByRole("button", { name: "Choose a configuration file" });
  await button.waitFor({ timeout: 10000 });
  await page.screenshot({ path: "shots/2-dialog.png" });
  console.log("accept:", await page.locator("[role=dialog] input[type=file]").getAttribute("accept"));
  // A: does the click ask for a file chooser at all?
  const chooser = page.waitForEvent("filechooser", { timeout: 5000 }).then(() => true, () => false);
  await button.click();
  console.log("A filechooser event:", await chooser);
  await sleep(1000);
  // B: no listener, so Playwright no longer intercepts: the native dialog.
  await button.click();
  fs.writeFileSync("clicked", "1");
  console.log("B clicked; waiting for check.ps1");
  await sleep(20000);
  await browser.close().catch(() => {});
})().catch((e) => { console.error(e); process.exit(1); });
