import { test } from "@playwright/test";

// Records the demo from docs/brief.md section 11 against the running app, and
// writes the README screenshots. Nothing shown is mocked.
const shots = "../docs/screenshots";
const pause = Number(process.env.DEMO_PAUSE_MS ?? 0);

test("demo", async ({ browser }) => {
  test.setTimeout(180_000);
  const size = { width: 1280, height: 800 };
  const context = await browser.newContext({ viewport: size, colorScheme: "light", recordVideo: { dir: "test-results/video", size } });
  const page = await context.newPage();
  const beat = () => page.waitForTimeout(pause);
  const result = () => page.getByText("Planned steps and what each one got").waitFor();

  // The flames need a moment to grow.
  await page.goto("/");
  await page.waitForTimeout(4000);
  await page.screenshot({ path: `${shots}/landing.png` });
  await page.emulateMedia({ colorScheme: "dark" });
  await page.waitForTimeout(500);
  await page.screenshot({ path: `${shots}/landing-dark.png` });
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/dashboard");
  await page.getByRole("button", { name: "concurrent duplicate capture" }).click();
  await beat();
  await page.screenshot({ path: `${shots}/scenarios.png` });
  await page.getByRole("button", { name: "Run scenario" }).click();
  await result();
  await page.getByText("Smallest sequence that still fails").waitFor();
  await beat();
  await page.screenshot({ path: `${shots}/failed-run.png`, fullPage: true });

  await page.goto("/docs/quickstart");
  await page.screenshot({ path: `${shots}/docs.png` });
  await page.goto("/compare");
  await page.getByRole("button", { name: "Run both" }).click();
  await page.getByText("same plan").waitFor();
  await page.getByRole("row").filter({ hasText: "fulfillment_count" }).waitFor();
  await beat();
  await page.screenshot({ path: `${shots}/compare.png` });

  await page.goto("/dashboard");
  await page.getByLabel("What could go wrong with your webhooks?").fill("What if capture arrives before authorization and the gateway retries twice?");
  await page.getByRole("button", { name: "Draft scenario" }).click();
  await page.getByText("Nothing has been sent yet").waitFor();
  await beat();
  await page.screenshot({ path: `${shots}/draft.png` });
  await page.getByRole("combobox", { name: "Target", exact: true }).click();
  await page.getByRole("option", { name: "demo-fixed" }).click();
  await page.getByRole("button", { name: "Run scenario" }).click();
  await result();
  await beat();
  await page.screenshot({ path: `${shots}/passed-run.png`, fullPage: true });
  await context.close();

  const phone = await browser.newContext({ viewport: { width: 390, height: 844 }, deviceScaleFactor: 2, colorScheme: "dark" });
  const small = await phone.newPage();
  await small.goto("/runs");
  await small.getByRole("link", { name: "concurrent duplicate capture" }).first().click();
  await small.getByText("Planned steps and what each one got").waitFor();
  await small.screenshot({ path: `${shots}/mobile-dark.png` });
  await small.emulateMedia({ colorScheme: "light" });
  await small.goto("/");
  await small.waitForTimeout(4000);
  await small.screenshot({ path: `${shots}/mobile-landing.png` });
  await phone.close();
});
