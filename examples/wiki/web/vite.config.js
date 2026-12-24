import { defineConfig } from "vite";
export default defineConfig({
  server: {
    proxy: {
      "/live": { target: "ws://localhost:8000", ws: true },
      "/v1": "http://localhost:8000",
      "/downloads": "http://localhost:8000",
      "/mcp": "http://localhost:8000",
    },
  },
});
