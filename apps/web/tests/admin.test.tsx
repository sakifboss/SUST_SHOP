import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { LoginForm, safeNext } from "@/components/admin/LoginForm";
import { PaymentReviewPanel } from "@/components/admin/PaymentReviewPanel";
import { adminApi, getCsrfToken, setCsrfToken } from "@/lib/admin-api";
import { productSchema, toProductRequest } from "@/schemas/product";
import type { AdminPayment } from "@/types/admin";

import { routerMock } from "./setup";
import { renderWithIntl } from "./utils";

function json(status: number, body: unknown) {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

beforeEach(() => setCsrfToken(null));
afterEach(() => vi.unstubAllGlobals());

describe("admin api client", () => {
  it("adds X-CSRF-Token to mutations only", async () => {
    const fetchMock = vi.fn().mockImplementation(() => Promise.resolve(json(200, { data: {} })));
    vi.stubGlobal("fetch", fetchMock);
    setCsrfToken("csrf-123");

    await adminApi.get("/orders");
    await adminApi.post("/payments/1/verify", { confirm_order: true });
    await adminApi.patch("/orders/1/status", { status: "SHIPPED" });
    await adminApi.put("/settings", {});
    fetchMock.mockImplementationOnce(() => Promise.resolve(new Response(null, { status: 204 })));
    await adminApi.delete("/products/1");

    const calls = fetchMock.mock.calls as [string, RequestInit][];
    expect(calls.map(([u]) => u)).toEqual([
      "/api/v1/admin/orders",
      "/api/v1/admin/payments/1/verify",
      "/api/v1/admin/orders/1/status",
      "/api/v1/admin/settings",
      "/api/v1/admin/products/1",
    ]);
    const token = (i: number) => new Headers(calls[i]?.[1].headers).get("X-CSRF-Token");
    expect(token(0)).toBeNull();
    expect([token(1), token(2), token(3), token(4)]).toEqual(["csrf-123", "csrf-123", "csrf-123", "csrf-123"]);
    expect(calls.every(([, init]) => init.credentials === "same-origin" && init.cache === "no-store")).toBe(true);
  });
});

describe("LoginForm", () => {
  it("validates, logs in, stores the CSRF token and redirects", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      json(200, { data: { admin: { id: 1, email: "o@x.com", username: "owner", full_name: "Owner", role: "OWNER" }, csrf_token: "tok-1" } }),
    );
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    renderWithIntl(<LoginForm />);

    await user.click(screen.getByRole("button", { name: "Log in" }));
    expect(await screen.findByText("Enter your email or username.")).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();

    await user.type(screen.getByLabelText("Email or username"), "owner");
    await user.type(screen.getByLabelText("Password"), "correct-horse-battery");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    await waitFor(() => expect(routerMock.replace).toHaveBeenCalledWith("/admin"));
    expect(getCsrfToken()).toBe("tok-1");
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/admin/auth/login");
    expect(JSON.parse(init.body as string)).toEqual({ login: "owner", password: "correct-horse-battery" });
  });

  it("shows a clear message for wrong credentials and lockout", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(401, { error: { code: "INVALID_CREDENTIALS", message: "x" } })));
    const user = userEvent.setup();
    renderWithIntl(<LoginForm />);
    await user.type(screen.getByLabelText("Email or username"), "owner");
    await user.type(screen.getByLabelText("Password"), "wrong");
    await user.click(screen.getByRole("button", { name: "Log in" }));
    expect(await screen.findByText("Wrong email/username or password.")).toBeInTheDocument();

    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(json(429, { error: { code: "ACCOUNT_LOCKED", message: "x" } })));
    await user.click(screen.getByRole("button", { name: "Log in" }));
    expect(await screen.findByText("Too many failed attempts. Try again in 15 minutes.")).toBeInTheDocument();
  });

  it("only redirects to admin pages", () => {
    expect(safeNext("/admin/orders")).toBe("/admin/orders");
    expect(safeNext("https://evil.example.com")).toBe("/admin");
    expect(safeNext("//evil.example.com")).toBe("/admin");
    expect(safeNext("/admin/login")).toBe("/admin");
    expect(safeNext(null)).toBe("/admin");
  });
});

const payment: AdminPayment = {
  id: 9,
  order_id: 3,
  order_number: "ORD-261201-ABCDEF",
  order_status: "PAYMENT_SUBMITTED",
  order_total_paisa: 109000,
  customer_name: "Rahim",
  customer_phone: "01712345678",
  method: "BKASH",
  transaction_id: "8N7A6B5C4D",
  sender_phone: "01912345678",
  amount_paisa: 109000,
  amount_matches: true,
  status: "PENDING_VERIFICATION",
  has_screenshot: true,
  screenshot_url: "/api/v1/admin/payments/9/screenshot",
  rejection_reason: null,
  admin_note: null,
  reviewed_at: null,
  reviewer_name: null,
  created_at: "2026-12-01T10:00:00Z",
};

describe("PaymentReviewPanel", () => {
  it("shows the TrxID, screenshot and the check-your-account reminder", () => {
    renderWithIntl(<PaymentReviewPanel payment={payment} onDone={vi.fn()} />);
    expect(screen.getByTestId("review-trx")).toHaveTextContent("8N7A6B5C4D");
    expect(screen.getByAltText("Payment screenshot for 8N7A6B5C4D")).toHaveAttribute("src", payment.screenshot_url);
    expect(screen.getByText("Check this TrxID in your own bKash account before verifying.")).toBeInTheDocument();
    expect(screen.queryByText(/Amount mismatch/)).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Verify & confirm order" })).toBeEnabled();
  });

  it("highlights a mismatch and requires acknowledgement before verifying", async () => {
    const fetchMock = vi.fn().mockResolvedValue(json(200, { data: { ...payment, status: "VERIFIED", order_status: "CONFIRMED" } }));
    vi.stubGlobal("fetch", fetchMock);
    const onDone = vi.fn();
    const user = userEvent.setup();
    renderWithIntl(<PaymentReviewPanel payment={{ ...payment, amount_paisa: 100000, amount_matches: false }} onDone={onDone} />);

    expect(screen.getByText("Amount mismatch: −৳90.00")).toBeInTheDocument();
    expect(screen.getByTestId("amount-box").className).toContain("border-red-400");
    const confirm = screen.getByRole("button", { name: "Verify & confirm order" });
    expect(confirm).toBeDisabled();
    expect(screen.getByRole("button", { name: "Verify only" })).toBeDisabled();

    await user.click(screen.getByRole("checkbox"));
    expect(confirm).toBeEnabled();
    await user.click(confirm);
    await waitFor(() => expect(onDone).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe("/api/v1/admin/payments/9/verify");
    expect(JSON.parse(init.body as string)).toEqual({ confirm_order: true, acknowledge_amount_mismatch: true });
  });

  it("requires a reason to reject", async () => {
    const fetchMock = vi.fn().mockResolvedValue(json(200, { data: { ...payment, status: "REJECTED" } }));
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    renderWithIntl(<PaymentReviewPanel payment={payment} onDone={vi.fn()} />);
    await user.click(screen.getByRole("button", { name: "Reject" }));
    const reject = screen.getByRole("button", { name: "Reject payment" });
    expect(reject).toBeDisabled();
    await user.type(screen.getByLabelText("Reason (the customer will see this)"), "TrxID not found");
    await user.click(reject);
    await waitFor(() => expect(fetchMock).toHaveBeenCalled());
    expect(JSON.parse((fetchMock.mock.calls[0] as [string, RequestInit])[1].body as string)).toEqual({ reason: "TrxID not found" });
  });

  it("shows the review result for reviewed payments without action buttons", () => {
    renderWithIntl(
      <PaymentReviewPanel payment={{ ...payment, status: "REJECTED", rejection_reason: "Not found", reviewer_name: "Owner", reviewed_at: payment.created_at }} onDone={vi.fn()} />,
    );
    expect(screen.getByText("Reason: Not found")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Verify/ })).not.toBeInTheDocument();
  });
});

describe("product form price conversion", () => {
  const base = {
    category_id: "4",
    name: "Rice",
    slug: "",
    sku: "",
    short_description: "",
    description: "",
    regular_price: "1250.50",
    sale_price: "",
    stock_quantity: "10",
    low_stock_threshold: "5",
    is_active: true,
    is_featured: false,
  };

  it("converts taka text to integer paisa", () => {
    const v = productSchema.parse(base);
    expect(v.regular_price).toBe(125050);
    expect(v.sale_price).toBeNull();
    expect(productSchema.parse({ ...base, regular_price: "1,250", sale_price: "999.9" })).toMatchObject({ regular_price: 125000, sale_price: 99990 });
    expect(productSchema.parse({ ...base, regular_price: "19.99" }).regular_price).toBe(1999);
  });

  it("rejects 3 decimals, zero and a sale price that is not lower", () => {
    const issue = (patch: Partial<typeof base>) => productSchema.safeParse({ ...base, ...patch }).error?.issues[0];
    expect(issue({ regular_price: "1250.505" })?.message).toBe("Use a number with at most 2 decimals, e.g. 1250.50");
    expect(issue({ regular_price: "0" })?.message).toBe("The price must be more than 0.");
    expect(issue({ regular_price: "" })?.message).toBe("Enter a price.");
    expect(issue({ sale_price: "1250.50" })?.path).toEqual(["sale_price"]);
    expect(issue({ stock_quantity: "1.5" })?.message).toBe("Stock must be a whole number.");
  });

  it("only sends stock on create", () => {
    const v = productSchema.parse(base);
    expect(toProductRequest(v, true)).toMatchObject({ category_id: 4, regular_price_paisa: 125050, sale_price_paisa: null, stock_quantity: 10, slug: null });
    expect(toProductRequest(v, false)).not.toHaveProperty("stock_quantity");
  });
});

describe("admin api client — empty responses", () => {
  it("returns undefined for 204 instead of throwing", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 204 })));
    await expect(adminApi.post("/auth/logout")).resolves.toBeUndefined();
  });
});
