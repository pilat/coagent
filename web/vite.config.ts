import type { IncomingMessage } from "node:http";
import react from "@vitejs/plugin-react";
import { defineConfig, type ProxyOptions } from "vite";

// COAGENT_API: "http://127.0.0.1:7878" (the daemon's api.listen) or "unix:/abs/path/api.sock".
const api = process.env.COAGENT_API ?? "http://127.0.0.1:7878";
const extraHosts = (process.env.COAGENT_WEB_ALLOWED_HOSTS ?? "")
  .split(",")
  .map((h) => h.trim())
  .filter(Boolean);

type Timed = IncomingMessage & { t0?: number };

function daemonProxy(): ProxyOptions {
  const common: ProxyOptions = {
    // Streams (TailOutput, StreamSessionEvents) may idle for long; never time them out.
    proxyTimeout: 0,
    timeout: 0,
    configure: (proxy) => {
      // The daemon's browser guard rejects any Origin not in api.origins; no Origin passes.
      proxy.on("proxyReq", (proxyReq, req) => {
        proxyReq.removeHeader("origin");
        proxyReq.removeHeader("referer");
        (req as Timed).t0 = performance.now();
      });
      // Dev-only: one log line per proxied call (time to headers, total, size). No bodies, no headers.
      proxy.on("proxyRes", (proxyRes, req) => {
        const t0 = (req as Timed).t0 ?? performance.now();
        const ttfb = performance.now() - t0;
        let bytes = 0;
        proxyRes.on("data", (chunk: Buffer) => {
          bytes += chunk.length;
        });
        proxyRes.on("end", () => {
          const name = (req.url ?? "").replace("/coagent.v1.", "");
          const total = performance.now() - t0;
          console.log(
            `[api] ${name} ${proxyRes.statusCode} ttfb=${ttfb.toFixed(0)}ms total=${total.toFixed(0)}ms ${(bytes / 1024).toFixed(1)}kB`,
          );
        });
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
  server: {
    host: "0.0.0.0",
    port: 8888,
    strictPort: true,
    allowedHosts: extraHosts, // IPs and localhost are always allowed by Vite
    proxy: { "^/coagent\\.v1\\.": daemonProxy() },
  },
  preview: {
    host: "0.0.0.0",
    port: 8888,
    strictPort: true,
    allowedHosts: extraHosts,
    proxy: { "^/coagent\\.v1\\.": daemonProxy() },
  },
});
