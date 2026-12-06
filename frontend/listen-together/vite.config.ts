import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],

  server: {
    host: "localhost",        // reachable from other machines/tunnels
    port: 5173,
    strictPort: true,

    // HMR over the same host/port the browser used, wss if page is https
    hmr: {
      // If you access the app via a public host (tunnel/domain), set it:
      // host: "music.sprinterp.tech",
      // clientPort: 443,
      // protocol: "wss",
    },

    // Proxy app traffic to the Go server so relative URLs work in dev
    proxy: {
      "/api": {
        target: "http://localhost:8080",
        changeOrigin: true,
        xfwd: true,
      },
      "/ws": {
        target: "ws://localhost:8080",
        ws: true,
        changeOrigin: true,
        xfwd: true 
      },
    },

    // If you're behind a tunnel/CDN, allow its hostname:
    allowedHosts: ["music.sprinterp.tech", ".sprinterp.tech", "localhost"],
  },
});