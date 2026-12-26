import { expect, test } from "@playwright/test";

test("giết order: đơn kẹt; outbox cứu được nhưng có thể gửi trùng", async ({ page }) => {
  test.setTimeout(90_000);
  await page.goto("/lost-message/");
  const outcome = page.locator(".outcome").last();
  const trial = async (action: string, guess: string, result: string) => {
    await page.getByLabel(guess).last().check();
    await page.getByRole("button", { name: action }).click();
    await page.getByRole("button", { name: "Tới cuối" }).click({ timeout: 15_000 });
    await expect(outcome).toHaveText(result);
  };

  await trial("Giết order và chạy", "Vẫn được thanh toán, đúng một lần", "Đơn kẹt ở pending, không ai xử lý. Bạn đoán chưa đúng.");
  await expect(page.locator(".node")).toHaveCount(3); // chưa có relay
  await page.getByLabel("Không còn ai biết là phải gửi message").check();

  await trial("Bật outbox và chạy", "Vẫn được thanh toán, đúng một lần", "Đơn được thanh toán đúng một lần. Bạn đoán đúng.");
  await expect(page.locator(".node", { hasText: "Relay" })).toContainText("đã gửi hết");
  await expect(page.locator(".node", { hasText: "Relay" })).toBeVisible();

  await trial("Giết relay và chạy", "Khách bị trừ tiền hai lần", "Khách bị trừ 2 lần, tổng 500.000đ. Bạn đoán đúng.");
  await trial("Bật inbox và chạy", "Vẫn được thanh toán, đúng một lần", "Đơn được thanh toán đúng một lần. Bạn đoán đúng.");

  await expect(page.getByRole("row", { name: /Đơn hàng/ }).getByRole("cell")).toHaveText(["pending", "paid", "paid", "paid"]);
  await expect(page.getByRole("row", { name: /Số lần trừ/ }).getByRole("cell")).toHaveText(["0", "1", "2", "1"]);
  expect(await page.locator(".scroll").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);

  // Trace phải mở được trong Jaeger và có đủ các service.
  const [jaeger] = await Promise.all([page.waitForEvent("popup"), page.getByRole("link", { name: "Xem trace" }).click()]);
  for (const service of ["order", "relay", "worker", "fakepay"]) {
    await expect(jaeger.getByText(service, { exact: true }).first()).toBeVisible({ timeout: 15_000 });
  }
});
