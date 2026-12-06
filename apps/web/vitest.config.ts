import { defineConfig } from "vitest/config";
import path from "node:path";

// Logic tests (*.test.ts) run in node; component tests (*.test.tsx) declare
// `// @vitest-environment jsdom` at the top and share src/test/setup.ts.
export default defineConfig({
  resolve: { alias: { "@": path.resolve(__dirname, "src") } },
  // tsconfig keeps "jsx": "preserve" for Next; tests need real JSX output.
  oxc: { jsx: { runtime: "automatic" } },
  test: {
    include: ["src/**/*.test.ts", "src/**/*.test.tsx"],
    exclude: ["e2e/**", "node_modules/**"],
    environment: "node",
    setupFiles: ["src/test/setup.ts"],
  },
});
