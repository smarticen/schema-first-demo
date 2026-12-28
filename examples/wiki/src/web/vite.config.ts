import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";
import checker from "vite-plugin-checker";

const backend = "http://127.0.0.1:8000";
const sdk =
  process.env.SF_WEB_SDK ||
  fileURLToPath(new URL("../../out/wiki/web", import.meta.url));

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),
    checker({
      typescript: {
        tsconfigPath: process.env.TSX_TSCONFIG_PATH ?? "../../tsconfig.json",
      },
    }),
  ],
  resolve: { alias: { "@gen": sdk } },
  build: {
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: "react",
              test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/,
            },
            {
              name: "protobuf",
              test: /(?:node_modules[\\/]@bufbuild[\\/]protobuf|web[\\/].+[\\/]v1)[\\/]/,
            },
          ],
        },
      },
    },
  },
  server: {
    host: "127.0.0.1",
    proxy: {
      // The local session checks the browser's Host and Origin together.
      "/rpc/": { target: backend, changeOrigin: false },
      "/live": { target: "ws://127.0.0.1:8000", ws: true },
      "/downloads": { target: backend },
      "/mcp": { target: backend },
    },
  },
});
