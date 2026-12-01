"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2 } from "lucide-react";
import { useState } from "react";
import { Controller, useForm } from "react-hook-form";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { isApiError } from "@/lib/api-client";
import { paisaToTakaInput } from "@/lib/money";
import { type ProductFormInput, productSchema, type ProductFormValues } from "@/schemas/product";
import type { AdminCategory, AdminProductDetail } from "@/types/admin";

const API_TO_FORM: Record<string, keyof ProductFormInput> = {
  category_id: "category_id",
  name: "name",
  slug: "slug",
  sku: "sku",
  regular_price_paisa: "regular_price",
  sale_price_paisa: "sale_price",
  stock_quantity: "stock_quantity",
  low_stock_threshold: "low_stock_threshold",
};

export function productDefaults(p?: AdminProductDetail): ProductFormInput {
  return {
    category_id: p ? String(p.category.id) : "",
    name: p?.name ?? "",
    slug: p?.slug ?? "",
    sku: p?.sku ?? "",
    short_description: p?.short_description ?? "",
    description: p?.description ?? "",
    regular_price: p ? paisaToTakaInput(p.regular_price_paisa) : "",
    sale_price: p?.sale_price_paisa ? paisaToTakaInput(p.sale_price_paisa) : "",
    stock_quantity: p ? String(p.stock_quantity) : "0",
    low_stock_threshold: p ? String(p.low_stock_threshold) : "5",
    is_active: p?.is_active ?? true,
    is_featured: p?.is_featured ?? false,
  };
}

interface ProductFormProps {
  categories: AdminCategory[];
  product?: AdminProductDetail;
  onSubmit: (values: ProductFormValues) => Promise<void>;
}

export function ProductForm({ categories, product, onSubmit }: ProductFormProps) {
  const create = !product;
  const [serverError, setServerError] = useState<string | null>(null);
  const { register, handleSubmit, control, formState, setError } = useForm<ProductFormInput, unknown, ProductFormValues>({
    resolver: zodResolver(productSchema),
    defaultValues: productDefaults(product),
  });
  const e = formState.errors;

  const submit = async (values: ProductFormValues) => {
    setServerError(null);
    try {
      await onSubmit(values);
    } catch (err) {
      if (!isApiError(err)) return setServerError("Something went wrong.");
      let mapped = false;
      for (const [field, code] of Object.entries(err.fields)) {
        const target = API_TO_FORM[field];
        if (target) {
          setError(target, { message: code.replaceAll("_", " ") });
          mapped = true;
        }
      }
      setServerError(mapped ? "Please fix the marked fields." : err.message);
    }
  };

  return (
    <form onSubmit={handleSubmit(submit)} noValidate className="space-y-6">
      <div className="grid gap-6 lg:grid-cols-3">
        <section className="space-y-4 rounded-xl border bg-card p-4 lg:col-span-2">
          <FieldGroup>
            <Field data-invalid={!!e.name}>
              <FieldLabel htmlFor="name">Name</FieldLabel>
              <Input id="name" {...register("name")} aria-invalid={!!e.name} />
              <FieldError>{e.name?.message}</FieldError>
            </Field>
            <div className="grid gap-4 sm:grid-cols-2">
              <Field data-invalid={!!e.slug}>
                <FieldLabel htmlFor="slug">Slug (optional)</FieldLabel>
                <Input id="slug" {...register("slug")} placeholder="auto from the name" aria-invalid={!!e.slug} />
                <FieldDescription>Used in the product URL.</FieldDescription>
                <FieldError>{e.slug?.message}</FieldError>
              </Field>
              <Field data-invalid={!!e.sku}>
                <FieldLabel htmlFor="sku">SKU (optional)</FieldLabel>
                <Input id="sku" {...register("sku")} aria-invalid={!!e.sku} />
                <FieldError>{e.sku?.message}</FieldError>
              </Field>
            </div>
            <Field>
              <FieldLabel htmlFor="short_description">Short description</FieldLabel>
              <Input id="short_description" {...register("short_description")} />
            </Field>
            <Field>
              <FieldLabel htmlFor="description">Description</FieldLabel>
              <Textarea id="description" rows={6} {...register("description")} />
            </Field>
          </FieldGroup>
        </section>

        <section className="space-y-4 rounded-xl border bg-card p-4">
          <FieldGroup>
            <Controller
              control={control}
              name="category_id"
              render={({ field, fieldState }) => (
                <Field data-invalid={!!fieldState.error}>
                  <FieldLabel htmlFor="category">Category</FieldLabel>
                  <Select value={field.value} onValueChange={field.onChange}>
                    <SelectTrigger id="category" className="w-full" aria-invalid={!!fieldState.error}>
                      <SelectValue placeholder="Choose a category" />
                    </SelectTrigger>
                    <SelectContent>
                      {categories.map((c) => (
                        <SelectItem key={c.id} value={String(c.id)}>
                          {c.parent_id ? `— ${c.name}` : c.name}
                          {!c.is_active && " (hidden)"}
                        </SelectItem>
                      ))}
                    </SelectContent>
                  </Select>
                  <FieldError>{fieldState.error?.message}</FieldError>
                </Field>
              )}
            />
            <Field data-invalid={!!e.regular_price}>
              <FieldLabel htmlFor="regular_price">Regular price (৳)</FieldLabel>
              <Input id="regular_price" inputMode="decimal" placeholder="1250.50" {...register("regular_price")} aria-invalid={!!e.regular_price} />
              <FieldError>{e.regular_price?.message}</FieldError>
            </Field>
            <Field data-invalid={!!e.sale_price}>
              <FieldLabel htmlFor="sale_price">Sale price (৳, optional)</FieldLabel>
              <Input id="sale_price" inputMode="decimal" {...register("sale_price")} aria-invalid={!!e.sale_price} />
              <FieldError>{e.sale_price?.message}</FieldError>
            </Field>
            <div className="grid grid-cols-2 gap-3">
              <Field data-invalid={!!e.stock_quantity}>
                <FieldLabel htmlFor="stock_quantity">Stock</FieldLabel>
                <Input id="stock_quantity" inputMode="numeric" disabled={!create} {...register("stock_quantity")} aria-invalid={!!e.stock_quantity} />
                {!create && <FieldDescription>Use “Adjust stock”.</FieldDescription>}
                <FieldError>{e.stock_quantity?.message}</FieldError>
              </Field>
              <Field data-invalid={!!e.low_stock_threshold}>
                <FieldLabel htmlFor="low_stock_threshold">Low stock at</FieldLabel>
                <Input id="low_stock_threshold" inputMode="numeric" {...register("low_stock_threshold")} />
                <FieldError>{e.low_stock_threshold?.message}</FieldError>
              </Field>
            </div>
            <Controller
              control={control}
              name="is_active"
              render={({ field }) => (
                <div className="flex items-center justify-between gap-2">
                  <label htmlFor="is_active" className="text-sm font-medium">
                    Visible in shop
                  </label>
                  <Switch id="is_active" checked={field.value} onCheckedChange={field.onChange} />
                </div>
              )}
            />
            <Controller
              control={control}
              name="is_featured"
              render={({ field }) => (
                <div className="flex items-center justify-between gap-2">
                  <label htmlFor="is_featured" className="text-sm font-medium">
                    Featured on home page
                  </label>
                  <Switch id="is_featured" checked={field.value} onCheckedChange={field.onChange} />
                </div>
              )}
            />
          </FieldGroup>
        </section>
      </div>
      {serverError && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{serverError}</AlertDescription>
        </Alert>
      )}
      <Button type="submit" size="lg" disabled={formState.isSubmitting}>
        {formState.isSubmitting && <Loader2 className="size-4 animate-spin" aria-hidden />}
        {create ? "Create product" : "Save changes"}
      </Button>
    </form>
  );
}
