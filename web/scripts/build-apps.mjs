import { build } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { viteSingleFile } from "vite-plugin-singlefile";
import fs from "node:fs";
import path from "node:path";

const apps = [
  { slug: "status-dashboard", title: "OBS Broadcast Status" },
  { slug: "scene-preview", title: "OBS Scene Switcher" },
  { slug: "audio-mixer", title: "OBS Audio Mixer" },
  { slug: "screenshot-gallery", title: "OBS Visual Monitor" },
];

const outRoot = path.resolve("../internal/web/dist/apps");
fs.mkdirSync(outRoot, { recursive: true });

for (const app of apps) {
  const htmlEntry = path.resolve(`apps/${app.slug}.html`);
  fs.mkdirSync(path.dirname(htmlEntry), { recursive: true });
  fs.writeFileSync(
    htmlEntry,
    `<!doctype html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>${app.title}</title>
</head>
<body class="bg-[#0b0f17] text-[#e6edf3]">
  <div id="root" data-mcp-app="${app.slug}"></div>
  <script type="module" src="/src/mcp-app-entry.tsx"></script>
</body>
</html>`,
  );

  await build({
    configFile: false,
    plugins: [react(), tailwindcss(), viteSingleFile()],
    build: {
      outDir: outRoot,
      emptyOutDir: false,
      rollupOptions: {
        input: htmlEntry,
      },
    },
  });

  // Vite preserves the relative "apps/" directory from input; hoist to outRoot/<slug>.html
  const nestedOut = path.join(outRoot, "apps", `${app.slug}.html`);
  const flatOut = path.join(outRoot, `${app.slug}.html`);
  if (fs.existsSync(nestedOut)) {
    fs.renameSync(nestedOut, flatOut);
  }
}

// Clean up generated entry stubs and nested output dir
fs.rmSync(path.resolve("apps"), { recursive: true, force: true });
fs.rmSync(path.join(outRoot, "apps"), { recursive: true, force: true });
console.log("Built 4 single-file MCP Apps bundles into", outRoot);
