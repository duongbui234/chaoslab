import { defineConfig } from "@playwright/test";

// Chạy trên hệ thống đang mở bằng "docker compose up", dùng Chrome có sẵn trên máy.
export default defineConfig({
  testDir: "e2e",
  reporter: "list",
  use: {
    baseURL: process.env.LAB_URL ?? "http://localhost:8080",
    channel: "chrome",
    trace: "retain-on-failure",
  },
});
