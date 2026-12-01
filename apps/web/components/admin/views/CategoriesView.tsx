"use client";

import { ImagePlus, LayoutGrid, Loader2, Plus } from "lucide-react";
import { useRef, useState } from "react";
import { toast } from "sonner";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { adminApi } from "@/lib/admin-api";
import { isApiError } from "@/lib/api-client";
import type { AdminCategory } from "@/types/admin";

import { ConfirmationDialog } from "../ConfirmationDialog";
import { PageHeader } from "../PageHeader";

interface Draft {
  id?: number;
  name: string;
  slug: string;
  parent_id: string;
  description: string;
  sort_order: string;
  is_active: boolean;
}

const emptyDraft: Draft = { name: "", slug: "", parent_id: "none", description: "", sort_order: "0", is_active: true };

export function CategoriesView() {
  const list = useAdminQuery("categories", () => adminApi.get<AdminCategory[]>("/categories"));
  const [draft, setDraft] = useState<Draft | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [toDelete, setToDelete] = useState<AdminCategory | null>(null);
  const fileFor = useRef<number | null>(null);
  const fileInput = useRef<HTMLInputElement>(null);

  const all = list.data ?? [];
  const parents = all.filter((c) => c.parent_id === null);
  const childrenOf = (id: number) => all.filter((c) => c.parent_id === id);

  const save = async () => {
    if (!draft) return;
    setSaving(true);
    setError(null);
    const body = {
      name: draft.name,
      slug: draft.slug.trim() || null,
      parent_id: draft.parent_id === "none" ? null : Number(draft.parent_id),
      description: draft.description.trim() || null,
      sort_order: Number.parseInt(draft.sort_order, 10) || 0,
      is_active: draft.is_active,
    };
    try {
      if (draft.id) await adminApi.put(`/categories/${draft.id}`, body);
      else await adminApi.post("/categories", body);
      toast.success(draft.id ? "Category saved" : "Category created");
      setDraft(null);
      list.reload();
    } catch (e) {
      if (!isApiError(e)) return setError("Something went wrong.");
      const f = e.fields;
      setError(f.parent_id === "max_depth" ? "Categories can only be 2 levels deep." : f.slug === "taken" ? "This slug is already used." : e.message);
    } finally {
      setSaving(false);
    }
  };

  const toggle = async (c: AdminCategory) => {
    try {
      await adminApi.put(`/categories/${c.id}`, {
        name: c.name,
        parent_id: c.parent_id,
        description: c.description,
        sort_order: c.sort_order,
        is_active: !c.is_active,
      });
      list.reload();
    } catch (e) {
      toast.error(isApiError(e) ? e.message : "Could not update.");
    }
  };

  const uploadImage = async (files: FileList | null) => {
    const id = fileFor.current;
    const file = files?.[0];
    if (!id || !file) return;
    const body = new FormData();
    body.append("image", file);
    try {
      await adminApi.upload(`/categories/${id}/image`, body);
      toast.success("Image updated");
      list.reload();
    } catch (e) {
      toast.error(isApiError(e) ? e.message : "Upload failed.");
    } finally {
      if (fileInput.current) fileInput.current.value = "";
    }
  };

  const row = (c: AdminCategory, child = false) => (
    <li key={c.id} className={child ? "flex items-center gap-3 py-2 pl-10" : "flex items-center gap-3 py-3"}>
      {c.image_url ? (
        // eslint-disable-next-line @next/next/no-img-element -- admin thumbnail
        <img src={c.image_url} alt="" className="size-10 rounded-md border object-cover" />
      ) : (
        <div className="flex size-10 items-center justify-center rounded-md border bg-muted">
          <LayoutGrid className="size-4 text-muted-foreground" aria-hidden />
        </div>
      )}
      <div className="min-w-0 flex-1">
        <p className="font-medium">
          {c.name} {!c.is_active && <Badge variant="secondary">Hidden</Badge>}
        </p>
        <p className="text-xs text-muted-foreground">
          /{c.slug} · {c.product_count} products{c.children_count ? ` · ${c.children_count} sub-categories` : ""}
        </p>
      </div>
      <Switch checked={c.is_active} onCheckedChange={() => void toggle(c)} aria-label={`${c.is_active ? "Hide" : "Show"} ${c.name}`} />
      <Button
        size="icon"
        variant="ghost"
        aria-label={`Upload image for ${c.name}`}
        onClick={() => {
          fileFor.current = c.id;
          fileInput.current?.click();
        }}
      >
        <ImagePlus className="size-4" />
      </Button>
      <Button
        size="sm"
        variant="outline"
        onClick={() =>
          setDraft({
            id: c.id,
            name: c.name,
            slug: c.slug,
            parent_id: c.parent_id ? String(c.parent_id) : "none",
            description: c.description ?? "",
            sort_order: String(c.sort_order),
            is_active: c.is_active,
          })
        }
      >
        Edit
      </Button>
      <Button size="sm" variant="ghost" className="text-destructive" onClick={() => setToDelete(c)}>
        Delete
      </Button>
    </li>
  );

  return (
    <>
      <PageHeader
        title="Categories"
        description="Two levels: main categories and sub-categories."
        actions={
          <Button onClick={() => setDraft(emptyDraft)}>
            <Plus className="size-4" aria-hidden /> New category
          </Button>
        }
      />
      <input ref={fileInput} type="file" accept="image/jpeg,image/png,image/webp" hidden onChange={(e) => void uploadImage(e.target.files)} />
      {list.error && <p className="text-destructive">{list.error}</p>}
      {!list.data && !list.error && <Loader2 className="mx-auto size-6 animate-spin text-muted-foreground" aria-label="Loading" />}
      {list.data && (
        <ul className="divide-y rounded-xl border bg-card px-4">
          {parents.length === 0 && <li className="py-6 text-center text-muted-foreground">No categories yet.</li>}
          {parents.map((p) => [row(p), ...childrenOf(p.id).map((c) => row(c, true))])}
        </ul>
      )}

      <Dialog open={draft !== null} onOpenChange={(o) => !o && setDraft(null)}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{draft?.id ? "Edit category" : "New category"}</DialogTitle>
            <DialogDescription>Leave the slug empty to create it from the name.</DialogDescription>
          </DialogHeader>
          {draft && (
            <div className="space-y-3">
              <div className="space-y-1">
                <Label htmlFor="cat-name">Name</Label>
                <Input id="cat-name" value={draft.name} onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div className="space-y-1">
                  <Label htmlFor="cat-slug">Slug</Label>
                  <Input id="cat-slug" value={draft.slug} onChange={(e) => setDraft({ ...draft, slug: e.target.value })} />
                </div>
                <div className="space-y-1">
                  <Label htmlFor="cat-sort">Sort order</Label>
                  <Input id="cat-sort" inputMode="numeric" value={draft.sort_order} onChange={(e) => setDraft({ ...draft, sort_order: e.target.value })} />
                </div>
              </div>
              <div className="space-y-1">
                <Label htmlFor="cat-parent">Parent</Label>
                <Select value={draft.parent_id} onValueChange={(v) => setDraft({ ...draft, parent_id: v })}>
                  <SelectTrigger id="cat-parent" className="w-full">
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">None (main category)</SelectItem>
                    {parents
                      .filter((p) => p.id !== draft.id)
                      .map((p) => (
                        <SelectItem key={p.id} value={String(p.id)}>
                          {p.name}
                        </SelectItem>
                      ))}
                  </SelectContent>
                </Select>
              </div>
              <div className="space-y-1">
                <Label htmlFor="cat-desc">Description</Label>
                <Textarea id="cat-desc" rows={2} value={draft.description} onChange={(e) => setDraft({ ...draft, description: e.target.value })} />
              </div>
              <div className="flex items-center justify-between">
                <Label htmlFor="cat-active">Visible in shop</Label>
                <Switch id="cat-active" checked={draft.is_active} onCheckedChange={(v) => setDraft({ ...draft, is_active: v })} />
              </div>
              {error && (
                <p role="alert" className="text-sm text-destructive">
                  {error}
                </p>
              )}
            </div>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={() => setDraft(null)} disabled={saving}>
              Cancel
            </Button>
            <Button onClick={() => void save()} disabled={saving || !draft?.name.trim()}>
              {saving && <Loader2 className="size-4 animate-spin" aria-hidden />}
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      <ConfirmationDialog
        open={toDelete !== null}
        onOpenChange={(o) => !o && setToDelete(null)}
        title={`Delete “${toDelete?.name ?? ""}”?`}
        description="Categories with products or sub-categories cannot be deleted. Move or archive them first."
        confirmLabel="Delete"
        destructive
        onConfirm={async () => {
          if (!toDelete) return;
          await adminApi.delete(`/categories/${toDelete.id}`);
          toast.success("Category deleted");
          list.reload();
        }}
      />
    </>
  );
}
