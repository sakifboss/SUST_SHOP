import { expect, test } from "@playwright/test";

/**
 * The money path, end to end in a real browser against the real stack:
 * home → product → cart → checkout → success → submit payment → tracking shows
 * "Payment submitted" → admin verifies & confirms → tracking shows "Confirmed".
 */
test("customer checkout with manual bKash payment, verified by the admin", async ({ page, browser }) => {
  const trx = `E2E${Date.now().toString(36).toUpperCase()}`.slice(0, 20);

  // Home → product page.
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.goto("/products?q=Miniket");
  await page.getByRole("link", { name: "Miniket Rice 5kg" }).first().click();
  await expect(page.getByRole("heading", { level: 1, name: "Miniket Rice 5kg" })).toBeVisible();

  // Add 2 to the cart.
  await page.getByRole("button", { name: "Increase quantity" }).click();
  await page.getByRole("button", { name: "Add to cart" }).first().click();
  await expect(page.getByText("Added to cart").first()).toBeVisible();

  // Cart: server quote with delivery.
  await page.goto("/cart");
  await page.getByRole("combobox", { name: "Delivery district" }).click();
  await page.getByRole("option", { name: "Dhaka", exact: true }).click();
  await expect(page.getByTestId("summary-total")).not.toHaveText("—");
  await page.getByRole("link", { name: "Proceed to checkout" }).click();

  // Checkout.
  await expect(page).toHaveURL(/\/checkout$/);
  await page.getByLabel("Full name").fill("E2E Customer");
  await page.getByLabel("Mobile number").fill("+880 1755-500111");
  await page.getByLabel("Full address").fill("House 1, Road 2, Gulshan");
  await page.getByRole("radio", { name: /bKash/ }).click();
  await expect(page.getByTestId("summary-total")).not.toHaveText("—");
  const total = (await page.getByTestId("summary-total").innerText()).trim();
  await page.getByRole("button", { name: "Place order" }).click();

  // Success page: exact amount, number, payment form.
  await expect(page).toHaveURL(/\/order\/success$/);
  await expect(page.getByTestId("amount-to-send")).toHaveText(total);
  await expect(page.getByTestId("payment-number")).toHaveText(/^01[3-9]\d{8}$/);
  const orderNumber = (await page.getByTestId("order-number").innerText()).trim();
  const trackingUrl = (await page.getByTestId("tracking-url").innerText()).trim();
  await page.getByLabel("Transaction ID (TrxID)").fill(trx);
  await page.getByLabel("Number you sent from").fill("01955500222");
  await page.getByRole("button", { name: "Submit payment" }).click();
  await expect(page.getByText("Payment submitted. We will verify it soon.")).toBeVisible();

  // Tracking: PAYMENT_SUBMITTED.
  await page.goto(trackingUrl);
  await expect(page.getByRole("heading", { level: 1 })).toContainText(orderNumber);
  await expect(page.getByText("Payment submitted").first()).toBeVisible();
  await expect(page.getByText("017****0111")).toBeVisible();

  // Admin (separate browser context = separate session): verify & confirm.
  const adminCtx = await browser.newContext();
  const admin = await adminCtx.newPage();
  await admin.goto("/admin/login");
  await admin.getByLabel("Email or username").fill(process.env.E2E_ADMIN_LOGIN ?? "");
  await admin.getByLabel("Password").fill(process.env.E2E_ADMIN_PASSWORD ?? "");
  await admin.getByRole("button", { name: "Log in" }).click();
  await expect(admin.getByRole("heading", { name: "Dashboard" })).toBeVisible();
  await admin.goto("/admin/payments");
  await admin.getByRole("row", { name: new RegExp(trx) }).click();
  await expect(admin.getByTestId("review-trx")).toHaveText(trx);
  await expect(admin.getByText(/Check this TrxID in your own bKash account/)).toBeVisible();
  await admin.getByRole("button", { name: "Verify & confirm order" }).click();
  await expect(admin.getByText(/Payment verified — order is confirmed/)).toBeVisible();
  await adminCtx.close();

  // Tracking: CONFIRMED.
  await page.reload();
  await expect(page.getByText("Confirmed").first()).toBeVisible();
  await expect(page.getByText("Payment verified").first()).toBeVisible();
});
