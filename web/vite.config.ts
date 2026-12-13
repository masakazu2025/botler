/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

const server = process.env.BOTLER_SERVER ?? "http://127.0.0.1:9000";

export default defineConfig({
  plugins: [react()],
  server: { proxy: { "/api": server } },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/setupTests.ts"],
  },
});
