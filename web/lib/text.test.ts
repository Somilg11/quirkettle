import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, it } from "vitest";

it("no file contains an em dash", () => {
  const root = join(process.cwd(), "..");
  const files = execFileSync("git", ["ls-files", "-co", "--exclude-standard"], { cwd: root, encoding: "utf8" }).trim().split("\n");
  const found = files.filter((f) => !f.endsWith(".png") && existsSync(join(root, f)) && /\u2014|&mdash;/.test(readFileSync(join(root, f), "utf8").replaceAll("|&mdash;/", "")));
  expect(files.length).toBeGreaterThan(50);
  expect(found).toEqual([]);
});
