import { defineConfig, devices } from "@playwright/test";

// Uses the installed Chrome, so no browser download is needed.
const web = `http://127.0.0.1:${process.env.PORT ?? 3000}`;
const api = process.env.QUIRKETTLE_API ?? "http://127.0.0.1:8787";

const chrome = { channel: "chrome" };

export default defineConfig({
  testDir: "e2e",
  fullyParallel: true,
  workers: 4,
  timeout: 15_000,
  reporter: "list",
  use: { baseURL: web, actionTimeout: 6_000, ...chrome },
  projects: [
    { name: "desktop", testMatch: /.*\.spec\.ts/, use: { ...devices["Desktop Chrome"], ...chrome } },
    { name: "mobile", testMatch: /.*\.spec\.ts/, use: { ...devices["Pixel 7"], ...chrome } },
    { name: "capture", testMatch: /.*\.capture\.ts/, use: { ...devices["Desktop Chrome"], ...chrome, viewport: { width: 1280, height: 800 } } },
  ],
  webServer: [
    { command: `cd .. && QUIRKETTLE_AI_PROVIDER=offline go run ./cmd/api --listen ${new URL(api).host} --data web/test-results/data`, url: `${api}/api/health` },
    { command: "npm run start", url: web },
  ],
});
