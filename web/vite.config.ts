import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// In dev, the API and WebSocket are proxied to the Go wsserver on :8080.
// In production the wsserver serves web/dist itself, so everything is same-origin.
export default defineConfig({
  plugins: [react()],
  server: {
    proxy: {
      "/ws": { target: "ws://localhost:8080", ws: true },
      "/api": "http://localhost:8080",
    },
  },
});
