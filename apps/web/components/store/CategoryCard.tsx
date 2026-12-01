import { LayoutGrid } from "lucide-react";
import Image from "next/image";
import Link from "next/link";

import type { Category } from "@/types/api";

export function CategoryCard({ category }: { category: Category }) {
  return (
    <Link
      href={`/categories/${category.slug}`}
      className="group flex flex-col items-center gap-2 rounded-xl border bg-card p-3 text-center transition-shadow hover:shadow-md"
    >
      <div className="relative aspect-square w-full overflow-hidden rounded-lg bg-muted">
        {category.image_url ? (
          <Image src={category.image_url} alt="" fill sizes="(min-width: 1024px) 12vw, (min-width: 640px) 22vw, 30vw" className="object-cover transition-transform group-hover:scale-105" />
        ) : (
          <div className="flex h-full items-center justify-center text-muted-foreground">
            <LayoutGrid className="size-8" aria-hidden />
          </div>
        )}
      </div>
      <span className="line-clamp-2 text-sm font-medium">{category.name}</span>
    </Link>
  );
}
