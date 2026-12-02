import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import wails from "@wailsio/runtime/plugins/vite";
import { fileURLToPath, URL } from "node:url";
import { readdirSync, readFileSync, statSync, unlinkSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { gzipSync } from "node:zlib";

// Comprime JS/CSS em gzip (nível máximo) e apaga o original: o executável
// embute só o .gz e o descomprime na primeira leitura (assets.go). O WebView2
// não aceita Content-Encoding em respostas servidas pelo próprio aplicativo.
function gzipAssets(): Plugin {
  let outDir = "";
  return {
    name: "raiox-gzip",
    apply: "build",
    configResolved(c) { outDir = c.build.outDir; },
    closeBundle() {
      const walk = (dir: string) => {
        for (const n of readdirSync(dir)) {
          const p = join(dir, n);
          if (statSync(p).isDirectory()) { walk(p); continue; }
          if (!/\.(js|mjs|css|svg|json)$/.test(n) || statSync(p).size < 1024) continue;
          const src = readFileSync(p);
          writeFileSync(p + ".gz", gzipSync(src, { level: 9, memLevel: 9 }));
          unlinkSync(p);
        }
      };
      walk(outDir);
    },
  };
}

// "mock" troca o backend do Wails por dados simulados, para ver a interface no
// navegador sem o aplicativo (npm run mock). "tauri" usa o backend em Rust
// (src-tauri) nas telas já migradas e os dados simulados no resto. Os builds
// normais usam o backend Go.
const BACKENDS: Record<string, string> = { mock: "./src/api/mock.ts", tauri: "./src/api/tauri.ts" };

export default defineConfig(({ mode }) => ({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  resolve: {
    alias: {
      "@backend": fileURLToPath(new URL(BACKENDS[mode] ?? "./src/api/wails.ts", import.meta.url)),
    },
  },
  build: {
    chunkSizeWarningLimit: 4000,
  },
  plugins: mode in BACKENDS ? [react()] : [react(), wails("./bindings"), gzipAssets()],
}));
