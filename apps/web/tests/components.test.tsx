import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import { PriceDisplay } from "@/components/store/PriceDisplay";
import { ProductCard } from "@/components/store/ProductCard";
import { QuantitySelector } from "@/components/store/QuantitySelector";
import { useCartStore } from "@/stores/cart";
import type { ProductCard as ProductCardData } from "@/types/api";

import { renderWithIntl } from "./utils";

describe("PriceDisplay", () => {
  it("shows only the regular price when there is no sale", () => {
    renderWithIntl(<PriceDisplay regularPaisa={125050} />);
    expect(screen.getByTestId("price")).toHaveTextContent("৳1,250.50");
    expect(screen.queryByTestId("regular-price")).not.toBeInTheDocument();
    expect(screen.queryByText(/off/)).not.toBeInTheDocument();
  });

  it("shows sale price, struck regular price and a floored discount from paisa", () => {
    // 450.00 → 420.00 is 6.67% off → shown as 6%.
    renderWithIntl(<PriceDisplay regularPaisa={45000} salePaisa={42000} />);
    expect(screen.getByTestId("price")).toHaveTextContent("৳420.00");
    expect(screen.getByTestId("regular-price")).toHaveTextContent("৳450.00");
    expect(screen.getByText("6% off")).toBeInTheDocument();
  });

  it("ignores a sale price that is not lower", () => {
    renderWithIntl(<PriceDisplay regularPaisa={1000} salePaisa={1000} />);
    expect(screen.getByTestId("price")).toHaveTextContent("৳10.00");
    expect(screen.queryByTestId("regular-price")).not.toBeInTheDocument();
  });

  it("can hide the badge", () => {
    renderWithIntl(<PriceDisplay regularPaisa={100000} salePaisa={75000} showBadge={false} />);
    expect(screen.queryByText("25% off")).not.toBeInTheDocument();
  });
});

describe("QuantitySelector", () => {
  it("increments and decrements within limits", () => {
    const onChange = vi.fn();
    const { rerender } = renderWithIntl(<QuantitySelector value={1} onChange={onChange} max={3} />);
    expect(screen.getByRole("button", { name: "Decrease quantity" })).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Increase quantity" }));
    expect(onChange).toHaveBeenLastCalledWith(2);

    rerender(<QuantitySelector value={3} onChange={onChange} max={3} />);
    expect(screen.getByRole("button", { name: "Increase quantity" })).toBeDisabled();
    fireEvent.click(screen.getByRole("button", { name: "Decrease quantity" }));
    expect(onChange).toHaveBeenLastCalledWith(2);
  });

  it("clamps typed values to [1, max] and never above 100", () => {
    const onChange = vi.fn();
    renderWithIntl(<QuantitySelector value={5} onChange={onChange} max={500} />);
    const input = screen.getByRole("textbox", { name: "Quantity" });
    fireEvent.change(input, { target: { value: "250" } });
    fireEvent.blur(input);
    expect(onChange).toHaveBeenLastCalledWith(100);

    fireEvent.change(input, { target: { value: "0" } });
    fireEvent.blur(input);
    expect(onChange).toHaveBeenLastCalledWith(1);
  });

  it("strips non-digits and restores the value when the input is emptied", () => {
    const onChange = vi.fn();
    renderWithIntl(<QuantitySelector value={4} onChange={onChange} />);
    const input = screen.getByRole("textbox", { name: "Quantity" });
    fireEvent.change(input, { target: { value: "-2a" } });
    expect(input).toHaveValue("2");
    fireEvent.change(input, { target: { value: "" } });
    fireEvent.blur(input);
    expect(onChange).toHaveBeenLastCalledWith(1);
  });
});

const card: ProductCardData = {
  id: 7,
  slug: "miniket-rice-5kg",
  name: "Miniket Rice 5kg",
  primary_image_url: "/uploads/products/2026/12/rice.png",
  regular_price_paisa: 45000,
  sale_price_paisa: 42000,
  discount_percent: 6,
  in_stock: true,
};

describe("ProductCard", () => {
  it("renders name, image, prices, discount and links", () => {
    renderWithIntl(<ProductCard product={card} />);
    expect(screen.getByRole("heading", { name: "Miniket Rice 5kg" })).toBeInTheDocument();
    expect(screen.getByAltText("Miniket Rice 5kg")).toHaveAttribute("src", card.primary_image_url);
    expect(screen.getByText("6% off")).toBeInTheDocument();
    expect(screen.getByText("In stock")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "View details" })).toHaveAttribute("href", "/products/miniket-rice-5kg");
  });

  it("adds the product to the cart with the effective price snapshot", () => {
    renderWithIntl(<ProductCard product={card} />);
    fireEvent.click(screen.getByRole("button", { name: "Add to cart" }));
    const items = useCartStore.getState().items;
    expect(items).toHaveLength(1);
    expect(items[0]).toMatchObject({ product_id: 7, quantity: 1, unit_price_paisa: 42000, slug: "miniket-rice-5kg" });
    useCartStore.getState().clear();
  });

  it("shows low stock and limits the cart to the known stock", () => {
    renderWithIntl(<ProductCard product={{ ...card, stock_quantity: 2 }} />);
    expect(screen.getByText("Only 2 left")).toBeInTheDocument();
    const button = screen.getByRole("button", { name: "Add to cart" });
    fireEvent.click(button);
    fireEvent.click(button);
    fireEvent.click(button);
    expect(useCartStore.getState().items[0]?.quantity).toBe(2);
    useCartStore.getState().clear();
  });

  it("disables Add to cart when out of stock and shows a placeholder without image", () => {
    renderWithIntl(<ProductCard product={{ ...card, in_stock: false, primary_image_url: null, sale_price_paisa: null, discount_percent: 0 }} />);
    expect(screen.getByRole("button", { name: "Out of stock" })).toBeDisabled();
    expect(screen.getByText("No image")).toBeInTheDocument();
    expect(screen.queryByText(/% off/)).not.toBeInTheDocument();
  });
});
