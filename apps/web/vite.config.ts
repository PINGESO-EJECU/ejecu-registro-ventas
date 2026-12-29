import { defineConfig } from "vitest/config"
import { fileURLToPath } from "node:url"
import react from "@vitejs/plugin-react"
import tailwindcss from "@tailwindcss/vite"
export default defineConfig(({ command }) => ({
  plugins: [react(), tailwindcss()],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  publicDir: command === "serve" ? "dev" : false,
  server: { proxy: { "/api": "http://localhost:5191" } },
  test: {
    coverage: {
      provider: "v8",
      include: ["src/**/*.{ts,tsx}"],
      exclude: [
        "src/**/*.test.{ts,tsx}",
        "src/**/*.d.ts",
        "src/tipos.ts",
        "src/components/ui/**",
      ],
      reporter: [
        "text",
        ["lcov", { projectRoot: fileURLToPath(new URL("../../", import.meta.url)) }],
      ],
    },
  },
}))
