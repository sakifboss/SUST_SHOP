import type { Metadata } from "next";
import { Suspense } from "react";

import { ProductEditorView } from "@/components/admin/views/ProductEditorView";

export const metadata: Metadata = { title: "Edit product" };

export default async function Page({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  return (
    <Suspense>
      <ProductEditorView id={id} />
    </Suspense>
  );
}
