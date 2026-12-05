import { readdir, readFile, writeFile } from "node:fs/promises";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const dist = fileURLToPath(new URL("../../dist/", import.meta.url));

async function htmlFiles(dir) {
  const entries = await readdir(dir, { withFileTypes: true });
  const nested = await Promise.all(
    entries.map((entry) => {
      const path = join(dir, entry.name);
      if (entry.isDirectory()) return htmlFiles(path);
      return entry.name.endsWith(".html") ? [path] : [];
    }),
  );
  return nested.flat();
}

const inlineScript = /<script(?![^>]*\bsrc=)[^>]*>/gi;
const problems = [];

for (const file of await htmlFiles(dist)) {
  const html = await readFile(file, "utf8");
  const matches = html.match(inlineScript) ?? [];
  const executable = matches.filter((tag) => !/type=["']application\/(ld\+)?json["']/i.test(tag));
  if (executable.length > 0)
    problems.push(`${file}: ${executable.length} inline script(s) would be blocked by the CSP`);
}

if (problems.length > 0) {
  console.error(problems.join("\n"));
  process.exit(1);
}

await writeFile(join(dist, ".gitkeep"), "");
console.log("verify-dist: no inline scripts, .gitkeep restored");
