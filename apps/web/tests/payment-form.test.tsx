import { fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { PaymentForm } from "@/components/order/PaymentForm";

import { renderWithIntl } from "./utils";

function mockFetch(status: number, body: unknown) {
  const fn = vi.fn().mockResolvedValue(new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }));
  vi.stubGlobal("fetch", fn);
  return fn;
}

afterEach(() => vi.unstubAllGlobals());

const TOKEN = "a".repeat(43);

async function fill(user: ReturnType<typeof userEvent.setup>, trx: string, phone: string) {
  await user.type(screen.getByLabelText("Transaction ID (TrxID)"), trx);
  await user.type(screen.getByLabelText("Number you sent from"), phone);
}

describe("PaymentForm", () => {
  it("prefills the amount with the order total in taka", () => {
    renderWithIntl(<PaymentForm token={TOKEN} method="BKASH" totalPaisa={109050} />);
    expect(screen.getByLabelText("Amount you sent (৳)")).toHaveValue("1090.50");
  });

  it("shows translated validation errors and does not submit", async () => {
    const fetchMock = mockFetch(201, {});
    const user = userEvent.setup();
    renderWithIntl(<PaymentForm token={TOKEN} method="BKASH" totalPaisa={109050} />);
    await fill(user, "ab", "12345");
    await user.clear(screen.getByLabelText("Amount you sent (৳)"));
    await user.type(screen.getByLabelText("Amount you sent (৳)"), "10.123");
    await user.click(screen.getByRole("button", { name: "Submit payment" }));

    expect(await screen.findByText("The transaction ID has 6–20 letters and numbers.")).toBeInTheDocument();
    expect(screen.getByText("Enter a valid Bangladeshi mobile number, e.g. 01712345678.")).toBeInTheDocument();
    expect(screen.getByText("Enter the amount you sent, e.g. 1090 or 1090.50.")).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("warns (but allows) an amount different from the total", async () => {
    const user = userEvent.setup();
    renderWithIntl(<PaymentForm token={TOKEN} method="BKASH" totalPaisa={109050} />);
    const amount = screen.getByLabelText("Amount you sent (৳)");
    await user.clear(amount);
    await user.type(amount, "1000");
    expect(screen.getByText(/different from the order total \(৳1,090\.50\)/)).toBeInTheDocument();
  });

  it("rejects a non-image screenshot on the client", async () => {
    const user = userEvent.setup({ applyAccept: false });
    renderWithIntl(<PaymentForm token={TOKEN} method="BKASH" totalPaisa={1000} />);
    await fill(user, "TRX123456", "01912345678");
    await user.upload(screen.getByLabelText("Payment screenshot (optional)"), new File(["x"], "a.pdf", { type: "application/pdf" }));
    await user.click(screen.getByRole("button", { name: "Submit payment" }));
    expect(await screen.findByText("Upload a JPG, PNG or WebP image.")).toBeInTheDocument();
  });

  it("submits multipart with normalized values in paisa and shows success", async () => {
    const fetchMock = mockFetch(201, {
      data: { order_number: "ORD-1", order_status: "PAYMENT_SUBMITTED", payment_status: "PENDING_VERIFICATION", transaction_id: "8N7A6B5C4D", amount_paisa: 109050, submitted_at: "" },
    });
    const onSubmitted = vi.fn();
    const user = userEvent.setup();
    renderWithIntl(<PaymentForm token={TOKEN} method="NAGAD" totalPaisa={109050} onSubmitted={onSubmitted} />);
    await fill(user, "8n7a 6b5c4d", "+8801912345678");
    await user.upload(screen.getByLabelText("Payment screenshot (optional)"), new File(["png"], "proof.png", { type: "image/png" }));
    await user.click(screen.getByRole("button", { name: "Submit payment" }));

    await waitFor(() => expect(onSubmitted).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe(`/api/v1/orders/${TOKEN}/payment`);
    const body = init.body as FormData;
    expect(body.get("transaction_id")).toBe("8N7A6B5C4D");
    expect(body.get("sender_phone")).toBe("01912345678");
    expect(body.get("amount_paisa")).toBe("109050");
    expect((body.get("screenshot") as File).name).toBe("proof.png");
    expect(new Headers(init.headers).get("Content-Type")).toBeNull(); // browser sets the multipart boundary
    expect(await screen.findByText("Payment submitted. We will verify it soon.")).toBeInTheDocument();
  });

  it("maps a duplicate TrxID from the server onto the field", async () => {
    mockFetch(409, { error: { code: "DUPLICATE_TRANSACTION", message: "x", fields: { transaction_id: "already_used" } } });
    const user = userEvent.setup();
    renderWithIntl(<PaymentForm token={TOKEN} method="BKASH" totalPaisa={1000} />);
    await fill(user, "TRX123456", "01912345678");
    fireEvent.submit(screen.getByRole("button", { name: "Submit payment" }).closest("form") as HTMLFormElement);
    expect(await screen.findByText("This transaction ID was already used.")).toBeInTheDocument();
    expect(screen.getByText("This transaction ID was already used. Check the ID in your bKash message.")).toBeInTheDocument();
  });
});
