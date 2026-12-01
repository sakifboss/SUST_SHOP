import { formatPaisa } from "@/lib/money";
import type { PaymentMethod } from "@/types/api";

/** Click-to-chat link: https://wa.me/<8801XXXXXXXXX>?text=<message>. The customer presses Send. */
export function whatsappLink(number: string, message?: string): string {
  const digits = number.replace(/\D/g, "");
  const base = `https://wa.me/${digits}`;
  return message ? `${base}?text=${encodeURIComponent(message)}` : base;
}

const METHOD_LABEL: Record<PaymentMethod, string> = { BKASH: "bKash", NAGAD: "Nagad" };

export interface OrderMessageInput {
  orderNumber: string;
  name?: string | null;
  totalPaisa: number;
  method: PaymentMethod;
  transactionId?: string | null;
  items: { name: string; quantity: number }[];
  trackUrl: string;
}

/** The pre-filled order message (PLAN §10). It is only sent if the customer presses Send in WhatsApp. */
export function buildOrderMessage(o: OrderMessageInput): string {
  const lines = ["Assalamu Alaikum, I have placed an order.", `Order: ${o.orderNumber}`];
  if (o.name) lines.push(`Name: ${o.name}`);
  lines.push(`Total: ${formatPaisa(o.totalPaisa)}`, `Payment: ${METHOD_LABEL[o.method]}`);
  if (o.transactionId) lines.push(`TrxID: ${o.transactionId}`);
  lines.push("Items:", ...o.items.map((i) => `- ${i.name} x ${i.quantity}`), `Track: ${o.trackUrl}`);
  return lines.join("\n");
}

export function orderWhatsAppLink(number: string, o: OrderMessageInput): string {
  return whatsappLink(number, buildOrderMessage(o));
}
