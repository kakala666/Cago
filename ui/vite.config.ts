import react from "@vitejs/plugin-react";
import { defineConfig } from "vitest/config";

// `vite` serves the frontend for cago-ui in development
// (FRONTEND_DEVSERVER_URL=http://localhost:9245); `vite --mode fake` serves it
// in a browser on lib/api's fake, without cagod.
export default defineConfig({
  plugins: [react()],
  server: { port: 9245, strictPort: true },
  build: {
    // Not dist itself: dist/.gitkeep keeps Go's embed of dist non-empty.
    outDir: "dist/app",
    emptyOutDir: true,
    target: "es2022",
  },
  test: {
    environment: "jsdom",
    globals: true,
    setupFiles: ["./src/test/setup.ts"],
    maxWorkers: 4,
    css: {
      // Processed, not blanked, so tests can read the tokens' values with ?raw.
      include: [/kit\/tokens\.css/],
      modules: { classNameStrategy: "non-scoped" },
    },
  },
});
