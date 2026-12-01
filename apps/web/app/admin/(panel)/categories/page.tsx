import type { Metadata } from "next";
import { Suspense } from "react";

import { CategoriesView } from "@/components/admin/views/CategoriesView";

export const metadata: Metadata = { title: "Categories" };

export default function Page() {
  return (
    <Suspense>
      <CategoriesView />
    </Suspense>
  );
}
