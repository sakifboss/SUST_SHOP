import { describe, expect, it } from "vitest";

import { discountPercent, effectivePrice, formatPaisa, paisaToTakaInput, takaToPaisa } from "@/lib/money";

describe("formatPaisa", () => {
  it.each([
    [0, "৳0.00"],
    [5, "৳0.05"],
    [100, "৳1.00"],
    [125050, "৳1,250.50"],
    [100000000, "৳1,000,000.00"],
    [-500, "-৳5.00"],
  ])("%i → %s", (paisa, expected) => {
    expect(formatPaisa(paisa)).toBe(expected);
  });

  it("rejects non-integers", () => {
    expect(() => formatPaisa(12.5)).toThrow(TypeError);
    expect(() => formatPaisa(Number.NaN)).toThrow(TypeError);
  });
});

describe("takaToPaisa", () => {
  it.each([
    ["1250.50", 125050],
    ["1250.5", 125050],
    ["1250", 125000],
    ["1,250.50", 125050],
    [" 0.01 ", 1],
    ["0", 0],
    ["007.10", 710],
  ])("%s → %i", (input, expected) => {
    expect(takaToPaisa(input)).toBe(expected);
  });

  it.each(["", "abc", "1.234", "-5", "1e3", "12.", ".5", "1 000", "99999999999999999999"])("rejects %s", (input) => {
    expect(takaToPaisa(input)).toBeNull();
  });

  it("avoids float rounding errors", () => {
    // 0.1 + 0.2 style problems: 19.99 must be exactly 1999.
    expect(takaToPaisa("19.99")).toBe(1999);
    expect(takaToPaisa("1.10")).toBe(110);
  });
});

describe("paisaToTakaInput", () => {
  it("formats without grouping", () => {
    expect(paisaToTakaInput(125050)).toBe("1250.50");
    expect(paisaToTakaInput(7)).toBe("0.07");
  });
});

describe("discountPercent / effectivePrice", () => {
  it("computes a floored percentage", () => {
    expect(discountPercent(100000, 75000)).toBe(25);
    expect(discountPercent(30000, 20000)).toBe(33);
    expect(discountPercent(1000, null)).toBe(0);
    expect(discountPercent(1000, 1000)).toBe(0);
    expect(discountPercent(1000, 1200)).toBe(0);
  });

  it("uses the sale price only when it is lower", () => {
    expect(effectivePrice(1000, 800)).toBe(800);
    expect(effectivePrice(1000, null)).toBe(1000);
    expect(effectivePrice(1000, 1500)).toBe(1000);
  });
});
