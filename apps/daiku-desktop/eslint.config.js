import js from "@eslint/js";
import reactHooks from "eslint-plugin-react-hooks";
import globals from "globals";
import tseslint from "typescript-eslint";

export default tseslint.config(
  { ignores: ["dist", "src/generated", "src-tauri"] },
  {
    files: ["**/*.{ts,tsx}"],
    extends: [js.configs.recommended, ...tseslint.configs.recommended],
    languageOptions: { globals: globals.browser },
    plugins: { "react-hooks": reactHooks },
    rules: reactHooks.configs.recommended.rules,
  },
  {
    // The seam (S-0066): pages reach the backend only through @/lib/bridge.
    files: ["src/**/*.{ts,tsx}"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            { group: ["@wailsio/runtime", "@wailsio/runtime/*"], message: "Import from @/lib/bridge instead." },
            // S-0068 drops this pattern with the @tauri-apps packages.
            { group: ["@tauri-apps/*"], message: "Import from @/lib/bridge instead." },
          ],
        },
      ],
    },
  },
  {
    // The bridge is the one file that may import @wailsio/runtime.
    files: ["src/lib/bridge.ts"],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            // S-0068 drops this pattern with the @tauri-apps packages.
            { group: ["@tauri-apps/*"], message: "Import from @/lib/bridge instead." },
          ],
        },
      ],
    },
  },
);
