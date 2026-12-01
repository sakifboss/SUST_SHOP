import { ImageOff } from "lucide-react";
import Image from "next/image";

import { cn } from "@/lib/utils";

interface ProductImageProps {
  src: string | null | undefined;
  alt: string;
  sizes: string;
  priority?: boolean;
  className?: string;
  noImageLabel: string;
}

/** Square product image with a neutral placeholder when there is no image. */
export function ProductImage({ src, alt, sizes, priority, className, noImageLabel }: ProductImageProps) {
  return (
    <div className={cn("relative aspect-square overflow-hidden rounded-lg bg-muted", className)}>
      {src ? (
        <Image src={src} alt={alt} fill sizes={sizes} priority={priority} className="object-cover" />
      ) : (
        <div className="flex h-full w-full flex-col items-center justify-center gap-1 text-muted-foreground">
          <ImageOff className="size-8" aria-hidden />
          <span className="text-xs">{noImageLabel}</span>
        </div>
      )}
    </div>
  );
}
