"use client";

import Image from "next/image";
import { useTranslations } from "next-intl";
import { useState } from "react";

import { cn } from "@/lib/utils";
import type { ProductImage as ProductImageData } from "@/types/api";

import { ProductImage } from "./ProductImage";

export function ProductGallery({ images, name }: { images: ProductImageData[]; name: string }) {
  const t = useTranslations("product");
  const [active, setActive] = useState(0);
  const current = images[active] ?? images[0];

  return (
    <div className="space-y-3">
      <ProductImage
        src={current?.url}
        alt={current?.alt_text || name}
        sizes="(min-width: 1024px) 45vw, 100vw"
        priority
        noImageLabel={t("noImage")}
        className="rounded-xl border"
      />
      {images.length > 1 && (
        <ul className="flex gap-2 overflow-x-auto">
          {images.map((img, i) => (
            <li key={img.url} className="shrink-0">
              <button
                type="button"
                onClick={() => setActive(i)}
                aria-label={t("imageOf", { index: i + 1, total: images.length })}
                aria-current={i === active}
                className={cn(
                  "relative block size-16 overflow-hidden rounded-md border-2 sm:size-20",
                  i === active ? "border-primary" : "border-transparent opacity-80 hover:opacity-100",
                )}
              >
                <Image src={img.url} alt="" fill sizes="80px" className="object-cover" />
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
