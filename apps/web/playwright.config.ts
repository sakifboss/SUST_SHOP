import { defineConfig, devices } from "@playwright/test";

/**
 * End-to-end tests run against the Docker Compose stack (make up), not a dev server:
 * the real Caddy-less dev stack with Postgres, the Go API and the built web app.
 */
export default defineConfig({
  testDir: "./e2e",
  globalSetup: "./e2e/global-setup.ts",
  timeout: 60_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  workers: 1,
  retries: process.env.CI ? 1 : 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: {
    baseURL: process.env.E2E_BASE_URL ?? "http://localhost:3000",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [{ name: "chromium-mobile", use: { ...devices["Pixel 7"] } }],
});
