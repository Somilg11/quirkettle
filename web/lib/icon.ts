import { readFileSync } from "node:fs";
import { join } from "node:path";

/** The logo as a data address, for images drawn at build time. */
export const icon = `data:image/svg+xml;base64,${readFileSync(join(process.cwd(), "app", "icon.svg")).toString("base64")}`;
