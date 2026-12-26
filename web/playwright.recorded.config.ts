import { defineConfig } from "@playwright/test";

// Thử bản tĩnh đúng như trên GitHub Pages: nằm dưới một thư mục con, không có API nào.
// Chạy "npm run build:recorded" trước.
const base = process.env.BASE_PATH ?? "/chaoslab";

export default defineConfig({
  testDir: "e2e-recorded",
  reporter: "list",
  use: { baseURL: `http://localhost:4173${base}/`, channel: "chrome", trace: "retain-on-failure" },
  webServer: {
    command: `rm -rf .site && mkdir .site && cp -r out .site${base} && python3 -m http.server 4173 --bind 127.0.0.1 --directory .site`,
    url: `http://localhost:4173${base}/`,
    stderr: "ignore", // http.server in mọi request ra stderr
  },
});
