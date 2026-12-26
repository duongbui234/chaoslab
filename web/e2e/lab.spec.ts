import { expect, test } from "@playwright/test";

test("đoán, gây lỗi, bật idempotency, rồi so sánh", async ({ page }) => {
  await page.goto("/");
  const notices = page.getByRole("complementary", { name: "Điện thoại của khách" }).getByRole("listitem");

  // Phải đoán trước khi chạy.
  const start = page.getByRole("button", { name: "Gây lỗi và chạy" });
  await expect(start).toBeDisabled();
  await page.getByRole("radio", { name: "1", exact: true }).check();
  await start.click();

  // Kết quả chỉ hiện sau khi phát lại xong, để không lộ trước đáp án.
  await expect(notices.first()).toBeVisible();
  await expect(page.getByText("Khách bị trừ 3 lần")).toHaveCount(0);
  // Sơ đồ từng biến mất trong lúc phát lại, nên phải kiểm tra đúng lúc này.
  await expect(page.locator(".node", { hasText: "Order service" })).toContainText("đang chờ, lần 2");
  await expect(page.locator(".node", { hasText: "Fakepay" })).toBeVisible();
  await expect(page.getByText("Khách bị trừ 3 lần, tổng 750.000đ. Bạn đoán 1 lần.")).toBeVisible({ timeout: 10_000 });
  await expect(notices).toHaveCount(3);
  await expect(page.getByText("Bị trừ thừa 500.000đ")).toBeVisible();

  await page.getByLabel("Order coi hết giờ chờ là thất bại và làm lại từ đầu").check();
  await expect(page.getByText("Đúng vậy.")).toBeVisible();

  await page.getByRole("group", { name: "Bạn đoán khách bị trừ tiền mấy lần?" }).last().getByRole("radio", { name: "1", exact: true }).check();
  await page.getByRole("button", { name: "Bật idempotency và chạy" }).click();
  await expect(page.getByText("Khách bị trừ 1 lần, tổng 250.000đ. Bạn đoán đúng.")).toBeVisible({ timeout: 10_000 });
  await expect(notices).toHaveCount(1);

  await page.getByRole("button", { name: "Chạy thêm ca không có lỗi để đối chứng" }).click();
  const charges = page.getByRole("row", { name: /Số lần trừ tiền/ }).getByRole("cell");
  await expect(charges).toHaveText(["3", "1", "1"]);

  // Bảng so sánh từng tràn sang và bị khung bên phải đè lên.
  const table = (await page.locator(".steps table").boundingBox())!;
  const bench = (await page.locator(".bench").boundingBox())!;
  expect(table.x + table.width).toBeLessThanOrEqual(bench.x);
});

test("không đoán vẫn chạy và chạy lại được", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" }); // không phát lại, hiện kết quả ngay
  await page.goto("/");
  await page.getByRole("button", { name: "Chạy luôn, không đoán" }).click();
  await expect(page.getByText("Khách bị trừ 3 lần, tổng 750.000đ.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Chạy lại" })).toBeEnabled();
});

test("báo lỗi rõ ràng khi lab không chạy được", async ({ page }) => {
  await page.route("/api/runs", (route) => route.fulfill({ status: 500, body: "tiêm lỗi: connection refused" }));
  await page.goto("/");
  await page.getByRole("button", { name: "Chạy luôn, không đoán" }).click();
  // Next.js cũng có một vùng role=alert ẩn để đọc tên trang, nên lọc theo nội dung.
  await expect(page.getByRole("alert").filter({ hasText: "connection refused" })).toBeVisible();
});
