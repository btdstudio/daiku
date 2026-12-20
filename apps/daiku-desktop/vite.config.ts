import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import { stripCspInDev } from "./vite.csp.ts";

export default defineConfig({
  plugins: [react(), tailwindcss(), stripCspInDev],
  resolve: { alias: { "@": path.resolve(import.meta.dirname, "src") } },
  build: {
    // The CSP blocks data: fonts, and some fontsource subsets are under Vite's
    // 4096-byte inline limit. Always emit fonts as files.
    assetsInlineLimit: (file) => (/\.(woff2?|ttf|otf)$/.test(file) ? false : undefined),
  },
  clearScreen: false,
  server: {
    port: 1420,
    strictPort: true,
    watch: { ignored: ["**/src-tauri/**"] },
  },
});
