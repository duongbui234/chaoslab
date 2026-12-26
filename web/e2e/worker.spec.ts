import { expect, test, type Page } from "@playwright/test";

// Chạy một lượt rồi tua tới cuối phần phát lại.
async function trial(page: Page, action: string, guess: string, outcome: string) {
  await page.locator(".guess").last().getByRole("radio", { name: guess, exact: true }).check();
  await page.getByRole("button", { name: action }).click();
  await page.getByRole("button", { name: "Tới cuối" }).click({ timeout: 15_000 });
  await expect(page.locator(".outcome").last()).toHaveText(outcome);
}

test("giết worker: inbox không đủ, thêm key mới đủ", async ({ page }) => {
  test.setTimeout(60_000);
  await page.goto("/");
  await page.getByRole("link", { name: "Lab 2: Worker bị giết" }).click();
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Worker chết sau khi trừ tiền");

  // Lượt đầu xem hết phần phát lại: phải thấy worker chết rồi sống lại trên sơ đồ.
  const worker = page.locator(".node", { hasText: "Worker" });
  await page.getByRole("radio", { name: "1", exact: true }).check();
  await page.getByRole("button", { name: "Giết worker và chạy" }).click();
  await expect(worker).toContainText("đã chết", { timeout: 15_000 });
  await expect(worker).toContainText("vừa sống lại");
  await expect(page.locator(".outcome")).toHaveCount(0);
  await expect(page.locator(".outcome")).toHaveText("Khách bị trừ 2 lần, tổng 500.000đ. Bạn đoán 1 lần.", { timeout: 15_000 });

  await trial(page, "Bật inbox và chạy", "1", "Khách bị trừ 2 lần, tổng 500.000đ. Bạn đoán 1 lần.");
  await page.getByLabel("Worker chết trước khi commit nên inbox vẫn trống").check();
  await trial(page, "Bật key và chạy", "1", "Khách bị trừ 1 lần, tổng 250.000đ. Bạn đoán đúng.");
  await expect(page.getByRole("row", { name: /Số request/ }).getByRole("cell")).toHaveText(["2", "2", "2"]);
  await expect(page.getByRole("row", { name: /Số lần trừ/ }).getByRole("cell")).toHaveText(["2", "2", "1"]);

  await trial(page, "Giết worker sau khi commit", "1", "Khách bị trừ 1 lần, tổng 250.000đ. Bạn đoán đúng.");
  await expect(page.getByText("Fakepay chỉ bị gọi 1 lần")).toBeVisible();

  // Bảng đủ bốn cột vẫn phải vừa khung, không bị cắt mất cột cuối.
  await page.getByRole("button", { name: "Chạy thêm ca worker không chết để đối chứng" }).click();
  await expect(page.getByRole("columnheader", { name: "Không chết" })).toBeVisible();
  expect(await page.locator(".scroll").evaluate((el) => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(0);
});
