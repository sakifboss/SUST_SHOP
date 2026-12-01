/** Click-to-chat link: https://wa.me/<8801XXXXXXXXX>?text=<message>. The customer presses Send. */
export function whatsappLink(number: string, message?: string): string {
  const digits = number.replace(/\D/g, "");
  const base = `https://wa.me/${digits}`;
  return message ? `${base}?text=${encodeURIComponent(message)}` : base;
}
