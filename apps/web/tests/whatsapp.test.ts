import { describe, expect, it } from "vitest";

import { buildOrderMessage, orderWhatsAppLink, whatsappLink } from "@/lib/whatsapp";

const order = {
  orderNumber: "ORD-261201-7K3QX9",
  name: "Rahim Uddin",
  totalPaisa: 112000,
  method: "BKASH" as const,
  items: [{ name: "Miniket Rice 5kg", quantity: 2 }],
  trackUrl: "https://shop.example.com/order/track/abc",
};

describe("buildOrderMessage", () => {
  it("matches the PLAN §10 format without a TrxID", () => {
    expect(buildOrderMessage(order)).toBe(
      [
        "Assalamu Alaikum, I have placed an order.",
        "Order: ORD-261201-7K3QX9",
        "Name: Rahim Uddin",
        "Total: ৳1,120.00",
        "Payment: bKash",
        "Items:",
        "- Miniket Rice 5kg x 2",
        "Track: https://shop.example.com/order/track/abc",
      ].join("\n"),
    );
  });

  it("adds the TrxID line only when submitted", () => {
    const msg = buildOrderMessage({ ...order, transactionId: "8N7A6B5C4D", method: "NAGAD" });
    expect(msg).toContain("Payment: Nagad\nTrxID: 8N7A6B5C4D\nItems:");
    expect(buildOrderMessage({ ...order, transactionId: null })).not.toContain("TrxID");
  });

  it("omits the name line when unknown", () => {
    expect(buildOrderMessage({ ...order, name: null })).not.toContain("Name:");
  });
});

describe("WhatsApp links", () => {
  it("uses wa.me with digits only", () => {
    expect(whatsappLink("+880 1712-345678")).toBe("https://wa.me/8801712345678");
  });

  it("URL-encodes Bangla text, newlines and the taka sign", () => {
    const link = orderWhatsAppLink("8801712345678", { ...order, items: [{ name: "মসুর ডাল ১ কেজি", quantity: 1 }] });
    const url = new URL(link);
    expect(url.origin + url.pathname).toBe("https://wa.me/8801712345678");
    expect(link).not.toMatch(/[\sঀ-৿৳]/); // nothing raw in the URL
    expect(link).toContain(encodeURIComponent("- মসুর ডাল ১ কেজি x 1"));
    const text = url.searchParams.get("text") ?? "";
    expect(text).toContain("- মসুর ডাল ১ কেজি x 1");
    expect(text.split("\n")[0]).toBe("Assalamu Alaikum, I have placed an order.");
  });
});
