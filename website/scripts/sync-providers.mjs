// Generates src/data/providers.json from the CLI's built-in provider
// registry (internal/config/defaults/providers.json), so the site lists the
// same providers the released binary has. Runs before `npm run build`,
// `npm run dev` and `npm run typecheck` (the pre* scripts in package.json);
// Netlify clones the whole repository, so the registry is always there.
// The output is git-ignored: never edit it by hand.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const site = join(dirname(fileURLToPath(import.meta.url)), "..");
const source = join(site, "..", "internal", "config", "defaults", "providers.json");
const target = join(site, "src", "data", "providers.json");

// "$comment" keys document the registry for people; the site has no use for them.
function strip(value) {
  if (Array.isArray(value)) return value.map(strip);
  if (value && typeof value === "object") {
    return Object.fromEntries(
      Object.entries(value)
        .filter(([key]) => !key.startsWith("$"))
        .map(([key, v]) => [key, strip(v)]),
    );
  }
  return value;
}

let registry;
try {
  registry = JSON.parse(readFileSync(source, "utf8"));
} catch (err) {
  console.error(`sync-providers: cannot read ${source}: ${err.message}`);
  process.exit(1);
}
const providers = strip(registry.providers ?? {});
delete providers.fake; // the test double, not a provider anyone uses

mkdirSync(dirname(target), { recursive: true });
writeFileSync(target, JSON.stringify({ providers }, null, 2) + "\n");
console.log(`sync-providers: ${Object.keys(providers).length} providers → src/data/providers.json`);
