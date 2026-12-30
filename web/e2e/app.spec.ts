import { readFile } from "node:fs/promises";
import { expect, test, type Locator, type Page } from "@playwright/test";

async function choose(within: Page | Locator, label: string, option: string) {
  const box = within.getByRole("combobox", { name: label, exact: true });
  await box.click();
  await box.page().getByRole("option", { name: option, exact: true }).click();
}

async function noOverflow(page: Page) {
  const extra = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(extra).toBeLessThanOrEqual(0);
}

test("the landing page explains the parts and leads to the dashboard", async ({ page }) => {
  await page.goto("/");
  for (const part of ["Compiler", "Runner", "Reference model", "Minimiser"]) await expect(page.getByText(part, { exact: true })).toBeVisible();
  await noOverflow(page);
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    await expect.poll(() => page.evaluate(lowContrast), { message: colorScheme }).toEqual([]);
  }
  for (const [link, url] of [["Open runs", "/runs"], ["Compare targets", "/compare"], ["llms.txt", "/llms.txt"], ["Dashboard", "/dashboard"]] as const) {
    await page.goto("/");
    await page.getByRole("link", { name: link, exact: true }).click();
    await expect(page).toHaveURL(url);
  }
  await expect(page.getByRole("button", { name: "Run scenario" })).toBeVisible();
});

test("the landing page shows failures and hands over to the dashboard", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("tab", { name: /Forged event/ }).click();
  await expect(page.getByRole("row").filter({ hasText: "rejected_without_mutation" })).toContainText("Fail");
  await page.getByRole("tab", { name: "CI", exact: true }).click();
  await expect(page.getByText("demo-fixed: 12 pass, 0 fail")).toBeVisible();
  await noOverflow(page);
  await page.getByRole("tab", { name: /Forged event/ }).click();
  await page.getByRole("link", { name: "Run it yourself" }).click();
  await expect(page.getByRole("heading", { name: "Tampered signature" })).toBeVisible();

  await page.goto("/");
  await page.getByLabel("Describe a failure").fill("The same capture arrives twice");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/dashboard\?idea=/);
  await expect(page.getByLabel("What could go wrong with your webhooks?")).toHaveValue("The same capture arrives twice");
  await expect(page.getByText("Nothing has been sent yet")).toHaveCount(0);
});

test("docs are readable by people and by language models", async ({ page, request }) => {
  const index = await (await request.get("/llms.txt")).text();
  const links = [...index.matchAll(/\((\/docs\/([a-z-]+)\.md)\)/g)];
  expect(links.length).toBe(9);
  const full = await (await request.get("/llms-full.txt")).text();
  for (const [, md, slug] of links) {
    const raw = await request.get(md!);
    expect(raw.headers()["content-type"]).toContain("text/markdown");
    expect(full).toContain((await raw.text()).trim());
    await page.goto(`/docs/${slug}`);
    await expect(page.getByRole("article").getByRole("heading", { level: 1 })).toBeVisible();
    await noOverflow(page);
    // Every link to another docs page or heading leads somewhere.
    const hrefs = await page.getByRole("main").locator("a[href^='/docs'], a[href^='#']").evaluateAll((as) => as.map((a) => (a as HTMLAnchorElement).href));
    for (const href of new Set(hrefs)) {
      const url = new URL(href);
      const html = await (await request.get(url.pathname)).text();
      if (url.hash) expect(html, href).toContain(`id="${url.hash.slice(1)}"`);
    }
  }
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    await expect.poll(() => page.evaluate(lowContrast), { message: colorScheme }).toEqual([]);
  }
  await page.goto("/docs");
  await expect(page).toHaveURL("/docs/quickstart");
});

test("a buggy run fails, is explained, minimised, and passes when replayed on fixed", async ({ page }) => {
  await page.goto("/dashboard");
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
  await choose(actions, "Target", "demo-fixed");
  await actions.getByRole("button", { name: "Replay smallest sequence" }).click();
  await expect(page.getByRole("link", { name: "Replay of an earlier run" })).toBeVisible();
  await expect(page.locator("h1 + [data-verdict]")).toContainText("Pass");
});

test("a hypothesis becomes a reviewed scenario with a real result", async ({ page }) => {
  await page.goto("/dashboard");
  await page.getByLabel("What could go wrong with your webhooks?").fill("What if capture arrives before authorization and the gateway retries twice?");
  await page.keyboard.press("Enter");
  await expect(page.getByText("Nothing has been sent yet")).toBeVisible();
  await expect(page.getByText("Composed offline", { exact: true })).toBeVisible();
  await expect(page.getByText("timeout after commit ×2")).toBeVisible();
  await choose(page, "Target", "demo-fixed");
  await page.getByRole("button", { name: "Run scenario" }).click();
  await expect(page.locator("h1 + [data-verdict]")).toContainText("Pass");
  await expect(page.getByText("timed out, then timed out, then 200")).toBeVisible();
});

test("compare shows both merchants on one plan", async ({ page }) => {
  await page.goto("/compare");
  await choose(page, "Scenario", "Captured before authorized");
  await page.getByRole("button", { name: "Run both" }).click();
  const row = page.getByRole("row").filter({ hasText: "order_status" });
  await expect(row.getByRole("cell").nth(2)).toContainText("attempted");
  await expect(row.getByRole("cell").nth(3)).toContainText("paid");
  await expect(page.getByText("same plan")).toBeVisible();
  await noOverflow(page);
});

test("editing is checked by the compiler and relabelled", async ({ page }) => {
  await page.goto("/dashboard");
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
  await page.goto("/dashboard");
  await page.getByRole("button", { name: "timeout after commit" }).click();
  await choose(page, "Target", "demo-fixed");
  await page.getByRole("button", { name: "Run scenario" }).click();
  const trace = page.getByRole("region", { name: "Trace" });
  await expect(trace.getByText("before retry 1")).toBeVisible();
  await trace.getByRole("radio", { name: "Not 2xx" }).press("Enter");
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
  await page.goto("/dashboard");
  await expect(page.getByRole("main").getByRole("alert")).toContainText("make api");
});

test("a full replay on the fixed merchant links to a comparison", async ({ page }) => {
  await page.goto("/dashboard");
  await page.getByRole("button", { name: "Duplicate capture", exact: true }).click();
  await page.getByRole("button", { name: "Run scenario" }).click();
  const actions = page.getByRole("region", { name: "Replay and export" });
  await actions.getByRole("button", { name: "Replay this run" }).click();
  await expect(page.getByText("Same logical outcome as the original.")).toBeVisible();
  await choose(actions, "Target", "demo-fixed");
  await actions.getByRole("button", { name: "Replay this run" }).click();
  await expect(page.getByText("The original ran on demo-buggy: fail.")).toBeVisible();
  await page.getByRole("link", { name: "Compare them" }).click();
  const row = page.getByRole("row").filter({ hasText: "fulfillment_count" });
  await expect(row.getByRole("cell").nth(2)).toContainText("Fail2");
  await expect(row.getByRole("cell").nth(3)).toContainText("Pass1");
});

test("a broken answer is contained instead of blanking the page", async ({ page }) => {
  await page.goto("/dashboard");
  await page.getByRole("button", { name: "Duplicate capture", exact: true }).click();
  await page.getByRole("button", { name: "Run scenario" }).click();
  await expect(page.locator("h1 + [data-verdict]")).toContainText("Fail");
  await page.route(/\/api\/runs\/run_[a-f0-9]+$/, async (r) => {
    const run = await (await r.fetch()).json();
    run.trace.snapshots = null;
    await r.fulfill({ json: run });
  });
  await page.reload();
  await expect(page.getByText("The trace could not be shown.")).toBeVisible();
  await expect(page.locator("h1 + [data-verdict]")).toContainText("Fail");

  await page.route("**/api/scenarios", (r) => r.fulfill({ json: [{}] }));
  await page.goto("/dashboard");
  await expect(page.getByRole("heading", { name: "This page could not be shown" })).toBeVisible();
  await page.unroute("**/api/scenarios");
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("button", { name: "Run scenario" })).toBeVisible();
});

test("every page fits small screens, obeys the content policy and is described", async ({ page, request }) => {
  const blocked: string[] = [];
  page.on("console", (m) => { if (/Content.Security.Policy/i.test(m.text())) blocked.push(m.text()); });
  const seen = new Set<string>();
  for (const path of ["/", "/dashboard", "/runs", "/compare", "/docs/quickstart", "/docs/api"]) {
    for (const width of [320, 390, 820]) {
      await page.setViewportSize({ width, height: 800 });
      await page.goto(path);
      await noOverflow(page);
    }
    const title = await page.title();
    expect(seen.has(title), title).toBe(false);
    seen.add(title);
    expect((await page.locator("meta[name=description]").getAttribute("content"))?.length).toBeGreaterThan(40);
    const local = ["/dashboard", "/runs", "/compare"].includes(path);
    await expect(page.locator("meta[name=robots][content*=noindex]")).toHaveCount(local ? 1 : 0);
    if (!local) {
      expect(new URL((await page.locator("link[rel=canonical]").getAttribute("href")) ?? "").pathname).toBe(path);
      const image = (await page.locator("meta[property='og:image']").getAttribute("content")) ?? "";
      expect((await request.get(new URL(image).pathname)).headers()["content-type"]).toBe("image/png");
    }
  }
  expect(blocked).toEqual([]);
  expect(await (await request.get("/sitemap.xml")).text()).toContain("/docs/your-backend");
  expect(await (await request.get("/robots.txt")).text()).toContain("Sitemap:");
});

test("the dashboard does not pass the API to other host names", async ({ request }) => {
  expect((await request.get("/api/runs")).status()).toBe(200);
  expect((await request.get("/api/runs", { headers: { Host: "evil.example" } })).status()).toBe(404);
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
    await page.goto("/dashboard");
    await page.getByRole("button", { name: "Timeout after commit" }).click();
    await expect(page.getByText("up to 2 retries")).toBeVisible();
    expect(await page.evaluate(lowContrast), colorScheme).toEqual([]);
    await page.getByRole("button", { name: "Run scenario" }).click();
    await expect(page.getByText("Smallest sequence that still fails")).toBeVisible();
    expect(await page.evaluate(lowContrast), `${colorScheme} run`).toEqual([]);
  }
});
