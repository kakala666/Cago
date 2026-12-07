// ESLint: TypeScript and React checks, and the frontend's layers
// (docs/ARCHITECTURE.md §10), checked by eslint-plugin-boundaries:
//
//   kit/         may use the third-party UI libraries; not features, lib/api, bindings, app
//   features/x/  kit, lib, other features' index.ts; not their insides, bindings, UI libraries
//   lib/api/     the only way to bindings and the Wails runtime; not features, app
//   app/         all of the above but bindings
//
// Every third-party package is disallowed until a policy below allows it.
import js from "@eslint/js";
import boundaries from "eslint-plugin-boundaries";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

/** Packages any layer may use. */
const COMMON_LIBS = [
  "react",
  "react-dom",
  "@tanstack/*",
  "i18next",
  "react-i18next",
  "react-hook-form",
];
/** Packages that decide how the UI looks: kit only. */
const UI_LIBS = ["@base-ui/react", "lucide-react", "@xterm/*", "codemirror", "@codemirror/*"];
/** Packages for tests. */
const TEST_LIBS = ["vitest", "@testing-library/*"];

export default tseslint.config(
  { ignores: ["dist/**", "bindings/**", "node_modules/**", "*.config.js"] },
  js.configs.recommended,
  ...tseslint.configs.strictTypeChecked,
  {
    languageOptions: {
      globals: globals.browser,
      parserOptions: { projectService: true, tsconfigRootDir: import.meta.dirname },
    },
  },
  reactHooks.configs.flat.recommended,
  {
    files: ["src/**/*.{ts,tsx}"],
    plugins: { boundaries },
    settings: {
      "import/resolver": { typescript: { project: "./tsconfig.json" } },
      "boundaries/include": ["src/**/*", "bindings/**/*"],
      "boundaries/elements": [
        { type: "app", pattern: "src/app" },
        { type: "kit", pattern: "src/kit" },
        { type: "api", pattern: "src/lib/api" },
        { type: "lib", pattern: "src/lib/*", capture: ["name"] },
        { type: "feature", pattern: "src/features/*", capture: ["name"] },
        { type: "test", pattern: "src/test" },
        { type: "bindings", pattern: "bindings" },
      ],
      "boundaries/files": [{ category: "test", pattern: "src/**/*.test.{ts,tsx}" }],
    },
    rules: {
      "boundaries/dependencies": [
        "error",
        {
          checkAllOrigins: true,
          default: "disallow",
          policies: [
            { allow: { to: { module: { origin: "external", source: COMMON_LIBS } } } },
            { allow: { dependency: { relationship: { to: "internal" } } } },
            {
              from: { element: { type: "kit" } },
              allow: { to: { module: { origin: "external", source: UI_LIBS } } },
            },
            {
              from: { element: { type: "api" } },
              allow: [
                { to: { element: { type: "bindings" } } },
                { to: { module: { origin: "external", source: "@wailsio/runtime" } } },
              ],
            },
            {
              from: { element: { type: ["lib", "api"] } },
              allow: { to: { element: { type: ["lib", "api"] } } },
            },
            {
              from: { element: { type: "feature" } },
              allow: [
                { to: { element: { type: ["kit", "lib", "api"] } } },
                { to: { element: { type: "feature", fileInternalPath: "index.ts" } } },
              ],
            },
            {
              from: { element: { type: "app" } },
              allow: [
                { to: { element: { type: ["kit", "lib", "api"] } } },
                { to: { element: { type: "feature", fileInternalPath: "index.ts" } } },
              ],
            },
            // Tests and their helpers may use anything but the bindings.
            {
              from: [{ element: { type: "test" } }, { file: { categories: "test" } }],
              allow: [
                { to: { element: { type: ["app", "kit", "lib", "api", "feature", "test"] } } },
                { to: { module: { origin: "external", source: TEST_LIBS } } },
              ],
            },
          ],
        },
      ],
    },
  },
  {
    rules: {
      // Wails' generated bindings have enums; the rest of the code compares with them.
      "@typescript-eslint/no-unnecessary-condition": "error",
      "@typescript-eslint/restrict-template-expressions": ["error", { allowNumber: true }],
    },
  },
);
