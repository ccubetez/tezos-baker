import { build } from "esbuild";
import { copyFile, mkdir } from "node:fs/promises";
await mkdir("ui/dist", { recursive: true });
await build({
  entryPoints: ["ui/src/main.tsx", "ui/wallet/wallet.tsx"],
  entryNames: "[name]",
  bundle: true,
  minify: true,
  outdir: "ui/dist",
  target: ["es2021", "safari15.4"],
  legalComments: "linked",
});
for (const name of ["index.html", "logo.svg"])
  await copyFile("ui/src/" + name, "ui/dist/" + name);

await copyFile("ui/wallet/wallet.html", "ui/dist/wallet.html");
