import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  build: {
    outDir: "../internal/web/dist",
    emptyOutDir: true,
    rollupOptions: {
      input: "index.html",
    },
  },
  server: {
    proxy: {
      "/api": "http://127.0.0.1:8765",
      "/screenshot": "http://127.0.0.1:8765",
      "/mcp": "http://127.0.0.1:8765",
      "/.well-known": "http://127.0.0.1:8765",
    },
  },
});
