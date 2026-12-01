"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { CheckCircle2, Loader2 } from "lucide-react";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { Controller, useForm, useWatch } from "react-hook-form";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { apiData, isApiError } from "@/lib/api-client";
import { formatPaisa, paisaToTakaInput, takaToPaisa } from "@/lib/money";
import { type PaymentInput, paymentSchema, type PaymentValues, SCREENSHOT_TYPES } from "@/schemas/payment";
import type { PaymentMethod, PaymentSubmitted } from "@/types/api";

export function submitPayment(token: string, values: PaymentValues): Promise<PaymentSubmitted> {
  const body = new FormData();
  body.set("transaction_id", values.transaction_id);
  body.set("sender_phone", values.sender_phone);
  body.set("amount_paisa", String(values.amount));
  if (values.screenshot) body.set("screenshot", values.screenshot);
  return apiData<PaymentSubmitted>(`/api/v1/orders/${encodeURIComponent(token)}/payment`, { method: "POST", body });
}

interface PaymentFormProps {
  token: string;
  method: PaymentMethod;
  totalPaisa: number;
  onSubmitted?: (result: PaymentSubmitted) => void;
}

/** TrxID + sender number + amount (+ optional screenshot). Submitting never verifies the payment. */
export function PaymentForm({ token, method, totalPaisa, onSubmitted }: PaymentFormProps) {
  const t = useTranslations("payment");
  const tv = useTranslations("validation");
  const tm = useTranslations("methods");
  const tc = useTranslations("checkout");
  const methodName = tm(method);
  const [serverError, setServerError] = useState<string | null>(null);
  const [done, setDone] = useState<PaymentSubmitted | null>(null);

  const form = useForm<PaymentInput, unknown, PaymentValues>({
    resolver: zodResolver(paymentSchema),
    defaultValues: { transaction_id: "", sender_phone: "", amount: paisaToTakaInput(totalPaisa), screenshot: undefined },
    mode: "onTouched",
  });
  const { register, handleSubmit, formState, setError, control } = form;
  const amountPaisa = takaToPaisa(useWatch({ control, name: "amount" }) ?? "");
  const err = (code?: string) => (code ? tv.has(code) ? tv(code) : tv("invalid") : undefined);

  const onSubmit = async (values: PaymentValues) => {
    setServerError(null);
    try {
      const res = await submitPayment(token, values);
      setDone(res);
      onSubmitted?.(res);
    } catch (e) {
      if (!isApiError(e)) return setServerError(tc("genericError"));
      if (e.code === "DUPLICATE_TRANSACTION") {
        setError("transaction_id", { message: "already_used" });
        return setServerError(t("duplicate", { method: methodName }));
      }
      if (e.code === "ORDER_NOT_AWAITING_PAYMENT") return setServerError(t("notAwaiting"));
      if (e.code === "PAYMENT_DEADLINE_PASSED") return setServerError(t("deadlinePassed"));
      if (e.status === 413) return setError("screenshot", { message: "file_size" });
      if (e.status === 415) return setError("screenshot", { message: "file_type" });
      if (e.status === 0) return setServerError(tc("networkError"));
      const map: Record<string, keyof PaymentInput> = { transaction_id: "transaction_id", sender_phone: "sender_phone", amount_paisa: "amount" };
      let mapped = false;
      for (const [field, code] of Object.entries(e.fields)) {
        const target = map[field];
        if (target) {
          setError(target, { message: code });
          mapped = true;
        }
      }
      if (!mapped) setServerError(tc("genericError"));
    }
  };

  if (done) {
    return (
      <Alert className="border-emerald-300 bg-emerald-50 text-emerald-950" role="status">
        <CheckCircle2 className="size-4" />
        <AlertTitle>{t("submitted")}</AlertTitle>
        <AlertDescription className="text-emerald-900">{t("submittedBody", { method: methodName })}</AlertDescription>
      </Alert>
    );
  }

  return (
    <form onSubmit={handleSubmit(onSubmit)} noValidate className="space-y-4 rounded-xl border bg-card p-4 sm:p-5" aria-labelledby="pay-form-title">
      <h2 id="pay-form-title" className="text-lg font-semibold">
        {t("formTitle")}
      </h2>
      <FieldGroup>
        <Field data-invalid={!!formState.errors.transaction_id}>
          <FieldLabel htmlFor="transaction_id">{t("transactionId")}</FieldLabel>
          <Input id="transaction_id" autoComplete="off" autoCapitalize="characters" spellCheck={false} placeholder="8N7A6B5C4D"
            aria-invalid={!!formState.errors.transaction_id} {...register("transaction_id")} />
          <FieldDescription>{t("transactionIdHint", { method: methodName })}</FieldDescription>
          <FieldError>{err(formState.errors.transaction_id?.message)}</FieldError>
        </Field>
        <Field data-invalid={!!formState.errors.sender_phone}>
          <FieldLabel htmlFor="sender_phone">{t("senderPhone")}</FieldLabel>
          <Input id="sender_phone" type="tel" inputMode="tel" autoComplete="tel" placeholder="01XXXXXXXXX"
            aria-invalid={!!formState.errors.sender_phone} {...register("sender_phone")} />
          <FieldError>{err(formState.errors.sender_phone?.message)}</FieldError>
        </Field>
        <Field data-invalid={!!formState.errors.amount}>
          <FieldLabel htmlFor="amount">{t("amount")}</FieldLabel>
          <Input id="amount" inputMode="decimal" autoComplete="off" aria-invalid={!!formState.errors.amount} {...register("amount")} />
          {amountPaisa !== null && amountPaisa > 0 && amountPaisa !== totalPaisa && (
            <FieldDescription className="text-amber-700">{t("amountMismatch", { total: formatPaisa(totalPaisa) })}</FieldDescription>
          )}
          <FieldError>{err(formState.errors.amount?.message)}</FieldError>
        </Field>
        <Controller
          control={control}
          name="screenshot"
          render={({ field, fieldState }) => (
            <Field data-invalid={!!fieldState.error}>
              <FieldLabel htmlFor="screenshot">{t("screenshot")}</FieldLabel>
              <Input
                id="screenshot"
                type="file"
                accept={SCREENSHOT_TYPES.join(",")}
                aria-invalid={!!fieldState.error}
                onBlur={field.onBlur}
                onChange={(e) => field.onChange(e.target.files?.[0] ?? undefined)}
              />
              <FieldDescription>{t("screenshotHint")}</FieldDescription>
              <FieldError>{err(fieldState.error?.message)}</FieldError>
            </Field>
          )}
        />
      </FieldGroup>
      {serverError && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{serverError}</AlertDescription>
        </Alert>
      )}
      <Button type="submit" size="lg" className="w-full sm:w-auto" disabled={formState.isSubmitting}>
        {formState.isSubmitting && <Loader2 className="size-4 animate-spin" aria-hidden />}
        {formState.isSubmitting ? t("submitting") : t("submit")}
      </Button>
    </form>
  );
}
