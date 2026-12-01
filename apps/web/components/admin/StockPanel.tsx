"use client";

import { Loader2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Textarea } from "@/components/ui/textarea";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { adminApi } from "@/lib/admin-api";
import { formatDateTime } from "@/lib/admin-format";
import { isApiError } from "@/lib/api-client";
import type { StockMovement } from "@/types/admin";

import { DataTable } from "./DataTable";

const LABEL: Record<StockMovement["movement_type"], string> = {
  INITIAL_STOCK: "Initial stock",
  MANUAL_ADJUSTMENT: "Adjustment",
  ORDER_RESERVED: "Order",
  ORDER_RELEASED: "Order returned",
};

/** Current stock, "Adjust stock" dialog (+/- with a required note) and the movement history. */
export function StockPanel({ productId, stock, onStockChange }: { productId: number; stock: number; onStockChange: (n: number) => void }) {
  const [page, setPage] = useState(1);
  const history = useAdminQuery(`moves-${productId}-${page}-${stock}`, () => adminApi.paged<StockMovement>(`/products/${productId}/stock-movements`, { page, page_size: 10 }), true);
  const [open, setOpen] = useState(false);
  const [change, setChange] = useState("");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const n = Number.parseInt(change, 10);
  const valid = /^-?\d+$/.test(change.trim()) && n !== 0 && note.trim().length > 0;

  const save = async () => {
    setBusy(true);
    setError(null);
    try {
      const res = await adminApi.post<{ stock_quantity: number }>(`/products/${productId}/stock-adjustments`, { quantity_change: n, note: note.trim() });
      onStockChange(res.stock_quantity);
      toast.success(`Stock is now ${res.stock_quantity}`);
      setOpen(false);
      setChange("");
      setNote("");
    } catch (e) {
      setError(isApiError(e) ? e.message : "Something went wrong.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="font-semibold">
          Stock: <span className="tabular-nums">{stock}</span>
        </h2>
        <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
          Adjust stock
        </Button>
      </div>
      <DataTable
        caption="Stock history"
        rows={history.data}
        error={history.error}
        meta={history.meta}
        onPageChange={setPage}
        rowKey={(m) => m.id}
        empty="No stock changes yet."
        columns={[
          { key: "date", header: "When", cell: (m) => <span className="whitespace-nowrap text-muted-foreground">{formatDateTime(m.created_at)}</span> },
          { key: "type", header: "Type", cell: (m) => LABEL[m.movement_type] + (m.order_number ? ` ${m.order_number}` : "") },
          {
            key: "change",
            header: "Change",
            className: "text-right",
            cell: (m) => <span className={m.quantity_change > 0 ? "text-emerald-700 tabular-nums" : "text-red-700 tabular-nums"}>{m.quantity_change > 0 ? `+${m.quantity_change}` : m.quantity_change}</span>,
          },
          { key: "after", header: "After", className: "text-right", cell: (m) => <span className="tabular-nums">{m.stock_after}</span> },
          { key: "note", header: "Note", cell: (m) => <span className="text-muted-foreground">{[m.note, m.admin_name].filter(Boolean).join(" — ")}</span> },
        ]}
      />
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Adjust stock</DialogTitle>
            <DialogDescription>Use a positive number to add (new delivery) or a negative number to remove (damaged, sold offline). Current stock: {stock}.</DialogDescription>
          </DialogHeader>
          <div className="space-y-3">
            <div className="space-y-1">
              <Label htmlFor="qty-change">Change</Label>
              <Input id="qty-change" inputMode="numeric" placeholder="e.g. 20 or -3" value={change} onChange={(e) => setChange(e.target.value)} />
              {valid && <p className="text-xs text-muted-foreground">New stock will be {stock + n}.</p>}
            </div>
            <div className="space-y-1">
              <Label htmlFor="qty-note">Note (required)</Label>
              <Textarea id="qty-note" rows={2} maxLength={500} value={note} onChange={(e) => setNote(e.target.value)} />
            </div>
            {error && (
              <p role="alert" className="text-sm text-destructive">
                {error}
              </p>
            )}
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setOpen(false)} disabled={busy}>
              Cancel
            </Button>
            <Button onClick={() => void save()} disabled={!valid || busy}>
              {busy && <Loader2 className="size-4 animate-spin" aria-hidden />}
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}
