import { svelte } from "@sveltejs/vite-plugin-svelte";
import { defineConfig } from "vite";

export default defineConfig({
  plugins: [svelte({ configFile: false })],
  // The panel allows nothing inside of the page itself, so every font and picture is a file.
  // .keep comes from public every time: without a file in dist the program does not compile.
  build: { assetsInlineLimit: 0 },
  // "npm run dev" next to "hopium serve --demo". The panel checks both names, so they are its own.
  server: {
    port: 5173,
    proxy: {
      "/api": {
        target: "http://localhost:8737",
        configure: (proxy) => proxy.on("proxyReq", (r) => r.hasHeader("origin") && r.setHeader("origin", "http://localhost:8737")),
        changeOrigin: true,
      },
    },
  },
});
