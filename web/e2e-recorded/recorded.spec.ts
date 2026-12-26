import { expect, test, type Page } from "@playwright/test";

const firstRun = async (page: Page, outcome: string) => {
  await page.getByRole("button", { name: "Chạy luôn, không đoán" }).click();
  await page.getByRole("button", { name: "Tới cuối" }).click();
  await expect(page.locator(".outcome")).toHaveText(outcome);
};

test("phát lại cả ba lab mà không cần hệ thống", async ({ page }) => {
  // Trang nằm trong thư mục con, nên quên basePath ở đâu là 404 ở đó.
  const broken: string[] = [];
  page.on("response", (r) => { if (r.status() >= 400) broken.push(`${r.status()} ${r.url()}`); });
  page.on("request", (r) => { if (r.url().includes("/api/")) broken.push(`gọi API: ${r.url()}`); });

  await page.goto("./");
  await expect(page.getByText(/một lần chạy thật đã ghi lúc \d/)).toBeVisible();
  await firstRun(page, "Khách bị trừ 3 lần, tổng 750.000đ.");
  await expect(page.getByRole("button", { name: "Xem lại" })).toBeEnabled();
  await expect(page.getByText(/^Bản ghi dài \d+ ms/)).toBeVisible();
  await expect(page.getByRole("link", { name: "Xem trace" })).toHaveCount(0);

  await page.getByRole("link", { name: "Lab 2: Worker bị giết" }).click();
  await firstRun(page, "Khách bị trừ 2 lần, tổng 500.000đ.");
  await page.getByRole("link", { name: "Lab 3: Đơn bị bỏ quên" }).click();
  await firstRun(page, "Đơn kẹt ở pending, không ai xử lý.");

  await page.reload(); // mở thẳng địa chỉ của một lab
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Order lưu đơn xong thì chết");
  expect(broken).toEqual([]);
});

test("lab 2 đi tới cuối và thấy ảnh trace", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("worker/");
  const trial = async (action: string) => {
    const before = await page.locator(".outcome").count();
    await page.locator(".guess").last().getByRole("radio", { name: "1", exact: true }).check();
    await page.getByRole("button", { name: action }).click();
    await expect(page.locator(".outcome")).toHaveCount(before + 1);
  };
  await trial("Giết worker và chạy");
  await trial("Bật inbox và chạy");
  await page.getByLabel("Worker chết trước khi commit nên inbox vẫn trống").check();
  await trial("Bật key và chạy");
  await page.getByText("Trace trong Jaeger có thấy worker chết không?").click();
  const image = page.getByRole("img", { name: /Trace trong Jaeger/ });
  await expect(image).toBeVisible();
  await expect.poll(() => image.evaluate((el: HTMLImageElement) => el.naturalWidth)).toBeGreaterThan(0); // qua mạng thì ảnh tới chậm
});

test("mất mạng lúc tải bản ghi thì bấm lại là được", async ({ page }) => {
  let online = false;
  await page.route("**/runs.json", (route) => (online ? route.continue() : route.abort()));
  await page.goto("./");
  await page.getByRole("button", { name: "Chạy luôn, không đoán" }).click();
  await expect(page.getByText("Không tải được bản ghi. Kiểm tra mạng rồi bấm lại.")).toBeVisible();
  online = true;
  await firstRun(page, "Khách bị trừ 3 lần, tổng 750.000đ.");
  await expect(page.getByText("Không tải được bản ghi")).toHaveCount(0);
});
