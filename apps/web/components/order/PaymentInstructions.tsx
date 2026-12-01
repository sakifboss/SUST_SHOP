"use client";

import { Clock } from "lucide-react";
import { useFormatter, useTranslations } from "next-intl";

import { CopyButton } from "@/components/shared/CopyButton";
import { formatPaisa, paisaToTakaInput } from "@/lib/money";
import type { PaymentAccount } from "@/types/api";

/** Exact amount + bKash/Nagad number with copy buttons, the right "Send Money / Payment / Cash Out" hint and the deadline. */
export function PaymentInstructions({ account, totalPaisa, dueAt }: { account: PaymentAccount; totalPaisa: number; dueAt: string }) {
  const t = useTranslations("payment");
  const tm = useTranslations("methods");
  const ta = useTranslations("accountTypes");
  const th = useTranslations("paymentHint");
  const format = useFormatter();
  const method = tm(account.method);

  return (
    <section aria-labelledby="pay-howto" className="space-y-4 rounded-xl border-2 border-primary/20 bg-primary/5 p-4 sm:p-5">
      <h2 id="pay-howto" className="text-lg font-semibold">
        {t("howTo")}
      </h2>
      <ol className="list-decimal space-y-1 pl-5 text-sm">
        <li>{t("step1", { amount: formatPaisa(totalPaisa), method })}</li>
        <li>{t("step2", { method })}</li>
        <li>{t("step3", { method })}</li>
      </ol>

      <dl className="grid gap-3 sm:grid-cols-2">
        <div className="rounded-lg border bg-background p-3">
          <dt className="text-xs text-muted-foreground">{t("amountToSend")}</dt>
          <dd className="mt-1 flex items-center justify-between gap-2">
            <span className="text-2xl font-bold tabular-nums" data-testid="amount-to-send">
              {formatPaisa(totalPaisa)}
            </span>
            <CopyButton value={paisaToTakaInput(totalPaisa)} label={t("amountToSend")} />
          </dd>
        </div>
        <div className="rounded-lg border bg-background p-3">
          <dt className="text-xs text-muted-foreground">{t("sendTo", { method })}</dt>
          <dd className="mt-1 flex items-center justify-between gap-2">
            <span className="text-2xl font-bold tracking-wide tabular-nums" data-testid="payment-number">
              {account.number}
            </span>
            <CopyButton value={account.number} label={t("sendTo", { method })} />
          </dd>
          <p className="mt-1 text-xs text-muted-foreground">
            {t("accountType")}: {ta(account.account_type)}
          </p>
        </div>
      </dl>

      <p className="rounded-md bg-amber-50 px-3 py-2 text-sm font-medium text-amber-950">{th(account.account_type, { method })}</p>
      {account.instructions && (
        <div className="text-sm">
          <p className="font-medium">{t("instructions")}</p>
          <p className="whitespace-pre-line text-muted-foreground">{account.instructions}</p>
        </div>
      )}
      <p className="flex items-center gap-2 text-sm font-medium text-amber-800">
        <Clock className="size-4" aria-hidden />
        {t("deadline", { date: format.dateTime(new Date(dueAt), { dateStyle: "medium", timeStyle: "short" }) })}
      </p>
    </section>
  );
}
