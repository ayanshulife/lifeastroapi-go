// Generate compact HTML parity fixtures from the same cases used by the PHP SDK.
import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { runInNewContext } from "node:vm";
import { gzipSync } from "node:zlib";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url));
const source = resolve(root, process.argv[2] ?? "../lifeastroapi-php/tests/fixtures/pdf/cases.json");
const js = {};
runInNewContext(readFileSync(resolve(root, "pdf/templates.gen.js"), "utf8"), js);
const fixtures = JSON.parse(readFileSync(source, "utf8")).map(({ id, fn, data, branding }) => {
  const name = /^render(.+)Html$/.exec(fn)[1];
  const kind = name[0].toLowerCase() + name.slice(1);
  const html = js.LifeAstroReport.render(kind, JSON.stringify(data), JSON.stringify(branding ?? {}));
  const sha256 = createHash("sha256").update(html).digest("hex");
  return { id, kind, data, branding, sha256 };
});
writeFileSync(resolve(root, "pdf/testdata/html-cases.json.gz"), gzipSync(JSON.stringify(fixtures), { level: 9 }));
