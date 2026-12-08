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
    // `make coverage`: a report to see gaps, no threshold (testing strategy
    // 08.12: logic in lib/ and hooks aims at about 90 %, UI goes through e2e).
    coverage: { provider: "v8", include: ["src/**/*.{ts,tsx}"], exclude: ["src/**/*.test.*", "src/test/**"], reporter: ["text-summary", "html"], reportsDirectory: "coverage" },
  },
});
