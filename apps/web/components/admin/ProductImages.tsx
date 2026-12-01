"use client";

import { ArrowDown, ArrowUp, Loader2, Trash2, Upload } from "lucide-react";
import { useRef, useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { adminApi, adminRequest } from "@/lib/admin-api";
import { isApiError } from "@/lib/api-client";
import { MAX_SCREENSHOT_BYTES, SCREENSHOT_TYPES } from "@/schemas/payment";
import type { AdminImage } from "@/types/admin";

const MAX_IMAGES = 10;

/** Upload (one request per file, max 5 MB each), reorder and delete product images. The first image is the main one. */
export function ProductImages({ productId, images, onChange }: { productId: number; images: AdminImage[]; onChange: (imgs: AdminImage[]) => void }) {
  const input = useRef<HTMLInputElement>(null);
  const [busy, setBusy] = useState(false);
  const [previews, setPreviews] = useState<string[]>([]);

  const upload = async (files: FileList | null) => {
    if (!files?.length) return;
    const list = Array.from(files).slice(0, MAX_IMAGES - images.length);
    const bad = list.find((f) => !(SCREENSHOT_TYPES as readonly string[]).includes(f.type) || f.size > MAX_SCREENSHOT_BYTES);
    if (bad) {
      toast.error(`${bad.name}: use JPG, PNG or WebP up to 5 MB.`);
      return;
    }
    setBusy(true);
    setPreviews(list.map((f) => URL.createObjectURL(f)));
    let current = images;
    try {
      for (const f of list) {
        const body = new FormData();
        body.append("images", f);
        current = await adminApi.upload<AdminImage[]>(`/products/${productId}/images`, body);
      }
      onChange(current);
      toast.success(list.length === 1 ? "Image uploaded" : `${list.length} images uploaded`);
    } catch (e) {
      onChange(current);
      toast.error(isApiError(e) ? e.message : "Upload failed.");
    } finally {
      previews.forEach((u) => URL.revokeObjectURL(u));
      setPreviews([]);
      setBusy(false);
      if (input.current) input.current.value = "";
    }
  };

  const move = async (index: number, dir: -1 | 1) => {
    const ids = images.map((i) => i.id);
    const j = index + dir;
    if (j < 0 || j >= ids.length) return;
    [ids[index], ids[j]] = [ids[j] as number, ids[index] as number];
    try {
      onChange(await adminApi.patch<AdminImage[]>(`/products/${productId}/images/order`, { image_ids: ids }));
    } catch (e) {
      toast.error(isApiError(e) ? e.message : "Could not reorder.");
    }
  };

  const remove = async (id: number) => {
    try {
      const res = await adminRequest<{ data: AdminImage[] }>(`/products/${productId}/images/${id}`, { method: "DELETE" });
      onChange(res.data);
      toast.success("Image deleted");
    } catch (e) {
      toast.error(isApiError(e) ? e.message : "Could not delete.");
    }
  };

  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="font-semibold">
          Images <span className="text-sm font-normal text-muted-foreground">({images.length}/{MAX_IMAGES})</span>
        </h2>
        <input ref={input} type="file" accept={SCREENSHOT_TYPES.join(",")} multiple hidden onChange={(e) => void upload(e.target.files)} aria-label="Upload images" />
        <Button size="sm" variant="outline" disabled={busy || images.length >= MAX_IMAGES} onClick={() => input.current?.click()}>
          {busy ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <Upload className="size-4" aria-hidden />} Upload
        </Button>
      </div>
      {images.length === 0 && previews.length === 0 && <p className="text-sm text-muted-foreground">No images yet. The first image is shown in the shop.</p>}
      <ul className="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-6">
        {images.map((img, i) => (
          <li key={img.id} className="space-y-1">
            <div className="relative">
              {/* eslint-disable-next-line @next/next/no-img-element -- admin preview */}
              <img src={img.url} alt={img.alt_text ?? ""} className="aspect-square w-full rounded-md border object-cover" />
              {i === 0 && <span className="absolute top-1 left-1 rounded bg-primary px-1.5 text-[10px] text-primary-foreground">Main</span>}
            </div>
            <div className="flex justify-center gap-1">
              <Button size="icon" variant="ghost" className="size-7" disabled={i === 0} onClick={() => void move(i, -1)} aria-label="Move left">
                <ArrowUp className="size-3.5 -rotate-90" />
              </Button>
              <Button size="icon" variant="ghost" className="size-7" disabled={i === images.length - 1} onClick={() => void move(i, 1)} aria-label="Move right">
                <ArrowDown className="size-3.5 -rotate-90" />
              </Button>
              <Button size="icon" variant="ghost" className="size-7 text-destructive" onClick={() => void remove(img.id)} aria-label="Delete image">
                <Trash2 className="size-3.5" />
              </Button>
            </div>
          </li>
        ))}
        {previews.map((u) => (
          <li key={u}>
            {/* eslint-disable-next-line @next/next/no-img-element -- local preview while uploading */}
            <img src={u} alt="" className="aspect-square w-full rounded-md border object-cover opacity-50" />
          </li>
        ))}
      </ul>
    </section>
  );
}
