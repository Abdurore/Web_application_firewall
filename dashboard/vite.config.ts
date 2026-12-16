/// <reference types="vitest/config" />
// Vite config. This file runs in Node (the dev server), NOT in the browser, so it is the
// one place allowed to read the admin token.
//
// SECURITY: Vite only copies variables whose names start with VITE_ into browser code.
// ADMIN_TOKEN has no such prefix, so it can never end up in the bundle. The dev proxy below
// adds it to /api requests on the way to the gateway; the browser never sees it.
import { defineConfig, loadEnv } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig(({ mode }) => {
  // "" = load every variable from .env files and the shell, not only VITE_ ones.
  // We only use it here, server-side.
  const env = loadEnv(mode, process.cwd(), "");
  const adminApi = env.ADMIN_API || "http://127.0.0.1:9090";
  const token = env.ADMIN_TOKEN || "";

  return {
    plugins: [react(), tailwindcss()],
    server: {
      host: "127.0.0.1", // never listen on the LAN
      port: 5173,
      strictPort: true,
      // DNS-rebinding guard: refuse requests whose Host header is not ours. Otherwise a
      // malicious site could point its own domain at 127.0.0.1 and read admin data
      // through this proxy (which adds the token for anyone who reaches it).
      allowedHosts: ["localhost", "127.0.0.1"],
      proxy: {
        "/api": {
          target: adminApi,
          changeOrigin: true,
          configure(proxy) {
            proxy.on("proxyReq", (proxyReq) => {
              // Ignore whatever the browser sent and use the server-side token.
              proxyReq.removeHeader("authorization");
              proxyReq.removeHeader("cookie");
              if (token) proxyReq.setHeader("Authorization", `Bearer ${token}`);
            });
          },
        },
      },
    },
    build: {
      // Recharts makes the bundle ~800 kB (230 kB gzipped). Fine for a localhost admin
      // tool loaded once; code-splitting would add complexity for little gain.
      chunkSizeWarningLimit: 1000,
    },
    preview: {
      host: "127.0.0.1",
      port: 4173,
      allowedHosts: ["localhost", "127.0.0.1"],
    },
    test: {
      environment: "jsdom",
      setupFiles: ["./test/setup.ts"],
      css: false,
      restoreMocks: true,
    },
  };
});
