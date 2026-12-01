import Link from "next/link";
import { useTranslations } from "next-intl";

import type { Category } from "@/types/api";

/** Horizontal category navigation (scrolls sideways on small screens). */
export function Navbar({ categories }: { categories: Category[] }) {
  const t = useTranslations("header");
  return (
    <nav aria-label={t("categories")} className="border-t">
      <ul className="mx-auto flex max-w-7xl gap-1 overflow-x-auto px-4 py-2 text-sm [scrollbar-width:none]">
        <li className="shrink-0">
          <Link href="/products" className="block rounded-full px-3 py-1.5 font-medium hover:bg-accent">
            {t("allProducts")}
          </Link>
        </li>
        {categories.map((c) => (
          <li key={c.slug} className="shrink-0">
            <Link href={`/categories/${c.slug}`} className="block rounded-full px-3 py-1.5 text-muted-foreground hover:bg-accent hover:text-foreground">
              {c.name}
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  );
}
