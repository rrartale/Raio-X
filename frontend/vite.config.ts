import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import wails from "@wailsio/runtime/plugins/vite";
import { fileURLToPath, URL } from "node:url";

// "mock" troca o backend do Wails por dados simulados, para ver a interface no
// navegador sem o aplicativo (npm run mock). Os builds normais usam o backend real.
export default defineConfig(({ mode }) => ({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  resolve: {
    alias: {
      "@backend": fileURLToPath(new URL(mode === "mock" ? "./src/api/mock.ts" : "./src/api/wails.ts", import.meta.url)),
    },
  },
  build: {
    chunkSizeWarningLimit: 4000,
  },
  plugins: mode === "mock" ? [react()] : [react(), wails("./bindings")],
}));
