import { readFile } from "node:fs/promises";
import { expect, test, type Page } from "@playwright/test";

async function noOverflow(page: Page) {
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(extra).toBeLessThanOrEqual(0);
}

test("a buggy run fails, is explained, minimised, and passes when replayed on fixed", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "concurrent duplicate capture" }).click();
  await expect(page.getByText("4 released together")).toBeVisible();
  await noOverflow(page);
  await page.getByRole("button", { name: "Run scenario" }).click();
  await expect(page).toHaveURL(/\/runs\/run_[a-f0-9]{32}$/);

  const row = page.getByRole("row").filter({ hasText: "fulfillment_count" });
  await expect(row).toContainText("Fail");
  await expect(row.getByRole("cell").nth(1)).toHaveText("1");
  await expect(row.getByRole("cell").nth(2)).toHaveText("4");
  await expect(row.getByRole("cell").nth(2)).toBeInViewport({ ratio: 1 });
  await expect(page.getByText("2 of 5 deliveries")).toBeVisible();
  await noOverflow(page);

  const bundle = page.waitForEvent("download");
  await page.getByRole("link", { name: "Replay bundle" }).click();
  expect((await bundle).suggestedFilename()).toBe("concurrent-duplicate-capture-demo-buggy.bundle.json");

  const save = async (link: string) => {
    const file = page.waitForEvent("download");
    await page.getByRole("link", { name: link, exact: true }).click();
    return readFile(await (await file).path(), "utf8");
  };
  const xml = await save("JUnit XML");
  expect(xml).toContain('failures="1" errors="0"');
  expect(xml).toContain('<failure message="expected 1, got 4" type="invariant_failure">');
  const json = JSON.parse(await save("Full JSON"));
  expect(json.verdict).toBe("fail");
  expect(json.assertions.find((a: { invariant: string }) => a.invariant === "fulfillment_count")).toMatchObject({ expected: 1, actual: 4, status: "fail" });

  const actions = page.getByRole("region", { name: "Replay and export" });
  await actions.getByLabel("Target").selectOption("demo-fixed");
  await actions.getByRole("button", { name: "Replay smallest sequence" }).click();
  await expect(page.getByRole("link", { name: "Replay of an earlier run" })).toBeVisible();
  await expect(page.locator("h1 + .verdict")).toContainText("Pass");
});

test("a hypothesis becomes a reviewed scenario with a real result", async ({ page }) => {
  await page.goto("/");
  await page.getByLabel("What could go wrong with your webhooks?").fill("What if capture arrives before authorization and the gateway retries twice?");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Nothing has been sent yet")).toBeVisible();
  await expect(page.getByText("Composed offline", { exact: true })).toBeVisible();
  await expect(page.getByText("timeout after commit ×2")).toBeVisible();
  await page.getByRole("combobox", { name: "Target", exact: true }).selectOption("demo-fixed");
  await page.getByRole("button", { name: "Run scenario" }).click();
  await expect(page.locator("h1 + .verdict")).toContainText("Pass");
  await expect(page.getByText("timed out, then timed out, then 200")).toBeVisible();
});

test("compare shows both merchants on one plan", async ({ page }) => {
  await page.goto("/compare");
  await page.getByLabel("Scenario").selectOption("captured-before-authorized");
  await page.getByRole("button", { name: "Run both" }).click();
  const row = page.getByRole("row").filter({ hasText: "order_status" });
  await expect(row.getByRole("cell").nth(2)).toContainText("attempted");
  await expect(row.getByRole("cell").nth(3)).toContainText("paid");
  await expect(page.getByText("same plan")).toBeVisible();
  await noOverflow(page);
});

test("editing is checked by the compiler and relabelled", async ({ page }) => {
  await page.goto("/");
  await page.getByText("Edit as YAML").click();
  const yaml = page.getByLabel("Scenario YAML");
  const source = await yaml.inputValue();
  await yaml.fill(source.replace("event: payment.captured", "event: payment.stolen"));
  await expect(page.getByText('"payment.stolen" is not in the catalog')).toBeVisible();
  await expect(page.getByRole("button", { name: "Run scenario" })).toBeDisabled();
  await yaml.fill(source.replace("seed: 42", "seed: 43"));
  await expect(page.getByText("Edited by you")).toBeVisible();
  await expect(page.getByRole("button", { name: "Run scenario" })).toBeEnabled();
});

test("the trace can be filtered and opened from the keyboard", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "timeout after commit" }).click();
  await page.getByRole("combobox", { name: "Target", exact: true }).selectOption("demo-fixed");
  await page.getByRole("button", { name: "Run scenario" }).click();
  const trace = page.getByRole("region", { name: "Trace" });
  await expect(trace.getByText("before retry 1")).toBeVisible();
  await trace.getByRole("button", { name: "Not 2xx" }).press("Enter");
  await expect(trace.getByRole("listitem")).toHaveCount(1);
  await trace.locator("summary").first().press("Enter");
  await expect(trace.getByText("no response within 300 ms")).toBeVisible();
  await trace.getByLabel("Search trace").fill("nothing like this");
  await expect(trace.getByText("Nothing in the trace matches.")).toBeVisible();
});

test("empty, missing and unreachable states are explained", async ({ page }) => {
  await page.route("**/api/runs", (r) => r.fulfill({ json: [] }));
  await page.goto("/runs");
  await expect(page.getByText("No runs yet.")).toBeVisible();
  await page.goto(`/runs/run_${"0".repeat(32)}`);
  await expect(page.getByRole("main").getByRole("alert")).toContainText("run not found");
  await page.route("**/api/**", (r) => r.abort());
  await page.goto("/");
  await expect(page.getByRole("main").getByRole("alert")).toContainText("make api");
});

test("a full replay on the fixed merchant links to a comparison", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("button", { name: "Duplicate capture", exact: true }).click();
  await page.getByRole("button", { name: "Run scenario" }).click();
  const actions = page.getByRole("region", { name: "Replay and export" });
  await actions.getByRole("button", { name: "Replay this run" }).click();
  await expect(page.getByText("Same logical outcome as the original.")).toBeVisible();
  await actions.getByLabel("Target").selectOption("demo-fixed");
  await actions.getByRole("button", { name: "Replay this run" }).click();
  await expect(page.getByText("The original ran on demo-buggy: fail.")).toBeVisible();
  await page.getByRole("link", { name: "Compare them" }).click();
  const row = page.getByRole("row").filter({ hasText: "fulfillment_count" });
  await expect(row.getByRole("cell").nth(2)).toContainText("Fail2");
  await expect(row.getByRole("cell").nth(3)).toContainText("Pass1");
});

test("pages recover when the API comes back", async ({ page }) => {
  let down = true;
  await page.route("**/api/runs", (r) => (down ? r.abort() : r.fulfill({ json: [] })));
  await page.goto("/runs");
  await expect(page.getByRole("main").getByRole("alert")).toContainText("make api");
  down = false;
  await expect(page.getByText("No runs yet.")).toBeVisible();
  await expect(page.getByRole("main").getByRole("alert")).toHaveCount(0);
});

// Paints each text colour over its ancestors' backgrounds and measures WCAG contrast.
function lowContrast(): string[] {
  const ctx = document.createElement("canvas").getContext("2d", { willReadFrequently: true });
  if (!ctx) return ["no canvas"];
  const luminance = (layers: string[]) => {
    ctx.clearRect(0, 0, 1, 1);
    for (const c of layers) {
      ctx.fillStyle = c;
      ctx.fillRect(0, 0, 1, 1);
    }
    const [r = 0, g = 0, b = 0] = [...ctx.getImageData(0, 0, 1, 1).data].map((v) => {
      const s = v / 255;
      return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };
  const bad: string[] = [];
  for (const el of document.querySelectorAll<HTMLElement>("body *")) {
    const own = [...el.childNodes].some((n) => n.nodeType === 3 && n.textContent?.trim());
    if (!own || !el.offsetParent || el.closest(":disabled, .skip")) continue;
    const layers: string[] = [];
    for (let p: HTMLElement | null = el; p; p = p.parentElement) layers.unshift(getComputedStyle(p).backgroundColor);
    const a = luminance(layers);
    const b = luminance([...layers, getComputedStyle(el).color]);
    const ratio = (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
    if (ratio < 4.5) bad.push(`${el.textContent?.trim().slice(0, 30)} ${ratio.toFixed(2)}`);
  }
  return bad;
}

test("text meets AA contrast in both themes", async ({ page }) => {
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    await page.goto("/");
    await page.getByRole("button", { name: "Timeout after commit" }).click();
    await expect(page.getByText("up to 2 retries")).toBeVisible();
    expect(await page.evaluate(lowContrast), colorScheme).toEqual([]);
    await page.getByRole("button", { name: "Run scenario" }).click();
    await expect(page.getByText("Smallest sequence that still fails")).toBeVisible();
    expect(await page.evaluate(lowContrast), `${colorScheme} run`).toEqual([]);
  }
});
