"use client";

import { useRouter } from "next/navigation";

import type { PaymentMethod } from "@/types/api";

import { PaymentForm } from "./PaymentForm";

/** Payment form on the tracking page; refreshes the server-rendered status after submission. */
export function TrackPayment({ token, method, totalPaisa }: { token: string; method: PaymentMethod; totalPaisa: number }) {
  const router = useRouter();
  return <PaymentForm token={token} method={method} totalPaisa={totalPaisa} onSubmitted={() => router.refresh()} />;
}
