import { defineConfig, devices } from "@playwright/test";

const port = 8090;

export default defineConfig({
  testDir: "tests/e2e",
  expect: { timeout: 10_000 },
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  reporter: process.env.CI ? "github" : "list",
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    trace: "retain-on-failure",
  },
  projects: [
    { name: "iphone-13", use: { ...devices["iPhone 13"], browserName: "chromium" } },
    { name: "pixel-7", use: { ...devices["Pixel 7"] } },
  ],
  webServer: {
    command: "go run .",
    cwd: "../..",
    url: `http://127.0.0.1:${port}/healthz`,
    reuseExistingServer: false,
    timeout: 120_000,
    env: {
      PORT: String(port),
      OWNER_EMAIL: "owner@example.com",
      MONGO_URI: "mongodb://127.0.0.1:1",
      REDIS_URL: "redis://127.0.0.1:1",
      SMTP_SENDER_1_EMAIL: "e2e-one@example.com",
      SMTP_SENDER_1_USERNAME: "e2e-one@example.com",
      SMTP_SENDER_1_PASSWORD: "not-a-real-password",
      SMTP_SENDER_2_EMAIL: "e2e-two@example.com",
      SMTP_SENDER_2_USERNAME: "e2e-two@example.com",
      SMTP_SENDER_2_PASSWORD: "not-a-real-password",
    },
  },
});
