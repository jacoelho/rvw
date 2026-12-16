import { build } from "esbuild";
import { mkdir, readFile, readdir, writeFile } from "node:fs/promises";
import { basename } from "node:path";

const bundle = await build({
  entryPoints: ["src/main.ts", "src/app.css"],
  bundle: true,
  loader: { ".svg": "text" },
  format: "esm",
  target: ["es2022", "safari16"],
  minify: true,
  outdir: "dist",
  write: false,
});
const assets = new Map(bundle.outputFiles.map((f) => [basename(f.path), f.contents]));
for (const file of ["index.html", "favicon.svg", "favicon.png"]) {
  assets.set(file, await readFile("src/" + file));
}

if (process.argv.includes("--check")) {
  const existing = new Set(await readdir("dist"));
  for (const [name, bytes] of assets) {
    if (existing.has(name) && (await readFile("dist/" + name)).equals(bytes)) existing.delete(name);
    else existing.add(name);
  }
  if (existing.size) {
    console.error(`web/dist differs from the build in ${[...existing].join(", ")}. Run make web and remove obsolete files.`);
    process.exitCode = 1;
  }
} else {
  await mkdir("dist", { recursive: true });
  for (const [name, bytes] of assets) await writeFile("dist/" + name, bytes);
}
