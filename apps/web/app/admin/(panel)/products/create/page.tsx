import type { Metadata } from "next";
import { Suspense } from "react";

import { ProductEditorView } from "@/components/admin/views/ProductEditorView";

export const metadata: Metadata = { title: "New product" };

export default function Page() {
  return (
    <Suspense>
      <ProductEditorView />
    </Suspense>
  );
}
