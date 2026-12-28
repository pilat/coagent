/// <reference types="vitest/config" />
import react from "@vitejs/plugin-react";
import { defineConfig, type ProxyOptions } from "vite";

// COAGENT_API: "http://127.0.0.1:7878" (the daemon's api.listen) or "unix:/abs/path/api.sock".
const api = process.env.COAGENT_API ?? "http://127.0.0.1:7878";
// COAGENT_WEB_HOST=0.0.0.0 opens the page and the proxy to the LAN over plain HTTP, token included.
const host = process.env.COAGENT_WEB_HOST || "127.0.0.1";
const extraHosts = (process.env.COAGENT_WEB_ALLOWED_HOSTS ?? "")
  .split(",")
  .map((h) => h.trim())
  .filter(Boolean);

function daemonProxy(): ProxyOptions {
  const common: ProxyOptions = {
    // Streams (TailOutput, StreamSessionEvents) may idle for long; never time them out.
    proxyTimeout: 0,
    timeout: 0,
    configure: (proxy) => {
      // The dev server's origin is not the daemon's own, and the guard passes a request without Origin.
      proxy.on("proxyReq", (proxyReq) => {
        proxyReq.removeHeader("origin");
        proxyReq.removeHeader("referer");
      });
    },
  };
  if (api.startsWith("unix:")) {
    return {
      ...common,
      target: { socketPath: api.slice("unix:".length), host: "localhost", port: 80 },
      headers: { Host: "localhost" },
    };
  }
  // changeOrigin rewrites Host to the target's host:port, which the loopback guard requires.
  return { ...common, target: api, changeOrigin: true };
}

export default defineConfig({
  plugins: [react()],
  html: { cspNonce: "COAGENT_STYLE_NONCE" },
  build: {
    license: { fileName: "licenses.md" },
    // The daemon embeds this directory (internal/webui).
    outDir: "../internal/webui/dist/client",
    emptyOutDir: true,
    // No data: URLs, so the daemon's CSP needs none.
    assetsInlineLimit: 0,
  },
  server: {
    host,
    port: 8888,
    strictPort: true,
    allowedHosts: extraHosts, // IPs and localhost are always allowed by Vite
    proxy: { "^/coagent\\.v1\\.": daemonProxy() },
  },
  test: {
    setupFiles: ["src/test/browser.ts"],
  },
});
