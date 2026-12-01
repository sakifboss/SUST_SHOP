import "@testing-library/jest-dom/vitest";

import { cleanup } from "@testing-library/react";
import { createElement } from "react";
import { afterEach, vi } from "vitest";

// next/image needs the Next.js runtime; a plain <img> is enough for unit tests.
const NEXT_ONLY_IMAGE_PROPS = new Set(["fill", "priority", "sizes", "quality", "placeholder", "blurDataURL"]);

vi.mock("next/image", () => ({
  default: (props: Record<string, unknown>) =>
    createElement("img", Object.fromEntries(Object.entries(props).filter(([k]) => !NEXT_ONLY_IMAGE_PROPS.has(k)))),
}));

export const routerMock = { push: vi.fn(), replace: vi.fn(), refresh: vi.fn(), back: vi.fn(), prefetch: vi.fn() };

vi.mock("next/navigation", () => ({
  useRouter: () => routerMock,
  usePathname: () => "/",
  useSearchParams: () => new URLSearchParams(),
  notFound: () => {
    throw new Error("NEXT_NOT_FOUND");
  },
}));

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  vi.clearAllMocks();
});
