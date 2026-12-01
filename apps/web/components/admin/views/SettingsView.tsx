"use client";

import { Loader2, Upload } from "lucide-react";
import { useRef, useState } from "react";
import { toast } from "sonner";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { useAdminQuery } from "@/hooks/use-admin-query";
import { adminApi } from "@/lib/admin-api";
import { isApiError } from "@/lib/api-client";
import { paisaToTakaInput, takaToPaisa } from "@/lib/money";
import type { AdminSettings } from "@/types/admin";
import type { AccountType } from "@/types/api";

import { PageHeader } from "../PageHeader";

type Form = Record<
  | "business_name"
  | "contact_phone"
  | "whatsapp_number"
  | "address"
  | "inside"
  | "outside"
  | "bkash_number"
  | "nagad_number"
  | "payment_instructions"
  | "payment_window_hours"
  | "store_closed_message",
  string
> & {
  bkash_enabled: boolean;
  nagad_enabled: boolean;
  bkash_account_type: AccountType | "";
  nagad_account_type: AccountType | "";
  store_open: boolean;
};

function toForm(s: AdminSettings): Form {
  return {
    business_name: s.business_name,
    contact_phone: s.contact_phone ?? "",
    whatsapp_number: s.whatsapp_number ? `0${s.whatsapp_number.slice(3)}` : "",
    address: s.address ?? "",
    inside: paisaToTakaInput(s.delivery_charge_inside_dhaka_paisa),
    outside: paisaToTakaInput(s.delivery_charge_outside_dhaka_paisa),
    bkash_enabled: s.bkash_enabled,
    bkash_number: s.bkash_number ?? "",
    bkash_account_type: s.bkash_account_type ?? "",
    nagad_enabled: s.nagad_enabled,
    nagad_number: s.nagad_number ?? "",
    nagad_account_type: s.nagad_account_type ?? "",
    payment_instructions: s.payment_instructions ?? "",
    payment_window_hours: String(s.payment_window_hours),
    store_open: s.store_open,
    store_closed_message: s.store_closed_message ?? "",
  };
}

const FIELD_LABEL: Record<string, string> = {
  business_name: "Business name",
  contact_phone: "Contact phone",
  whatsapp_number: "WhatsApp number",
  delivery_charge_inside_dhaka_paisa: "Delivery inside Dhaka",
  delivery_charge_outside_dhaka_paisa: "Delivery outside Dhaka",
  bkash_number: "bKash number",
  bkash_account_type: "bKash account type",
  nagad_number: "Nagad number",
  nagad_account_type: "Nagad account type",
  payment_window_hours: "Payment window",
};

export function SettingsView() {
  const q = useAdminQuery("settings", () => adminApi.get<AdminSettings>("/settings"));
  return q.data ? <SettingsForm key={q.data.updated_at} initial={q.data} onSaved={q.reload} /> : q.error ? <p className="text-destructive">{q.error}</p> : <Loader2 className="mx-auto mt-20 size-6 animate-spin" />;
}

function SettingsForm({ initial, onSaved }: { initial: AdminSettings; onSaved: () => void }) {
  const [f, setF] = useState<Form>(() => toForm(initial));
  const [busy, setBusy] = useState(false);
  const [errors, setErrors] = useState<string[]>([]);
  const logoInput = useRef<HTMLInputElement>(null);
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setF((s) => ({ ...s, [k]: v }));

  const save = async () => {
    const inside = takaToPaisa(f.inside);
    const outside = takaToPaisa(f.outside);
    if (inside === null || outside === null) return setErrors(["Delivery charges must be numbers with at most 2 decimals."]);
    setBusy(true);
    setErrors([]);
    try {
      await adminApi.put("/settings", {
        business_name: f.business_name,
        contact_phone: f.contact_phone || null,
        whatsapp_number: f.whatsapp_number || null,
        address: f.address || null,
        delivery_charge_inside_dhaka_paisa: inside,
        delivery_charge_outside_dhaka_paisa: outside,
        bkash_enabled: f.bkash_enabled,
        bkash_number: f.bkash_number || null,
        bkash_account_type: f.bkash_account_type || null,
        nagad_enabled: f.nagad_enabled,
        nagad_number: f.nagad_number || null,
        nagad_account_type: f.nagad_account_type || null,
        payment_instructions: f.payment_instructions || null,
        payment_window_hours: Number.parseInt(f.payment_window_hours, 10) || 0,
        store_open: f.store_open,
        store_closed_message: f.store_closed_message || null,
      });
      toast.success("Settings saved");
      onSaved();
    } catch (e) {
      if (!isApiError(e)) return setErrors(["Something went wrong."]);
      const list = Object.entries(e.fields).map(([k, v]) => `${FIELD_LABEL[k] ?? k}: ${v.replaceAll("_", " ")}`);
      setErrors(list.length ? list : [e.message]);
    } finally {
      setBusy(false);
    }
  };

  const uploadLogo = async (files: FileList | null) => {
    const file = files?.[0];
    if (!file) return;
    const body = new FormData();
    body.append("image", file);
    try {
      await adminApi.upload("/settings/logo", body);
      toast.success("Logo updated");
      onSaved();
    } catch (e) {
      toast.error(isApiError(e) ? e.message : "Upload failed.");
    }
  };

  const text = (k: keyof Form, label: string, props: React.ComponentProps<typeof Input> = {}) => (
    <div className="space-y-1">
      <Label htmlFor={k}>{label}</Label>
      <Input id={k} value={f[k] as string} onChange={(e) => set(k, e.target.value as never)} {...props} />
    </div>
  );

  const method = (m: "bkash" | "nagad", label: string) => (
    <div className="space-y-3 rounded-lg border p-3">
      <div className="flex items-center justify-between">
        <Label htmlFor={`${m}_enabled`} className="text-base font-semibold">
          {label}
        </Label>
        <Switch id={`${m}_enabled`} checked={f[`${m}_enabled`]} onCheckedChange={(v) => set(`${m}_enabled`, v)} />
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        {text(`${m}_number`, `${label} number`, { inputMode: "tel", placeholder: "01XXXXXXXXX" })}
        <div className="space-y-1">
          <Label htmlFor={`${m}_type`}>Account type</Label>
          <Select value={f[`${m}_account_type`]} onValueChange={(v) => set(`${m}_account_type`, v as AccountType)}>
            <SelectTrigger id={`${m}_type`} className="w-full">
              <SelectValue placeholder="Choose" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="PERSONAL">Personal (Send Money)</SelectItem>
              <SelectItem value="MERCHANT">Merchant (Payment)</SelectItem>
              <SelectItem value="AGENT">Agent (Cash Out)</SelectItem>
            </SelectContent>
          </Select>
        </div>
      </div>
    </div>
  );

  return (
    <>
      <PageHeader title="Settings" description="Business details, delivery charges and payment numbers." />
      <div className="grid gap-6 xl:grid-cols-2">
        <section className="space-y-4 rounded-xl border bg-card p-4">
          <h2 className="font-semibold">Business</h2>
          <div className="flex items-center gap-3">
            {initial.logo_url ? (
              // eslint-disable-next-line @next/next/no-img-element -- admin preview
              <img src={initial.logo_url} alt="Logo" className="size-14 rounded-md border object-cover" />
            ) : (
              <div className="size-14 rounded-md border bg-muted" />
            )}
            <input ref={logoInput} type="file" accept="image/jpeg,image/png,image/webp" hidden onChange={(e) => void uploadLogo(e.target.files)} />
            <Button variant="outline" size="sm" onClick={() => logoInput.current?.click()}>
              <Upload className="size-4" aria-hidden /> Upload logo
            </Button>
          </div>
          {text("business_name", "Business name")}
          <div className="grid gap-3 sm:grid-cols-2">
            {text("contact_phone", "Contact phone", { inputMode: "tel" })}
            {text("whatsapp_number", "WhatsApp number", { inputMode: "tel", placeholder: "01XXXXXXXXX" })}
          </div>
          <div className="space-y-1">
            <Label htmlFor="address">Address</Label>
            <Textarea id="address" rows={2} value={f.address} onChange={(e) => set("address", e.target.value)} />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            {text("inside", "Delivery inside Dhaka (৳)", { inputMode: "decimal" })}
            {text("outside", "Delivery outside Dhaka (৳)", { inputMode: "decimal" })}
          </div>
          <div className="space-y-3 rounded-lg border p-3">
            <div className="flex items-center justify-between">
              <Label htmlFor="store_open" className="text-base font-semibold">
                Store open for orders
              </Label>
              <Switch id="store_open" checked={f.store_open} onCheckedChange={(v) => set("store_open", v)} />
            </div>
            {!f.store_open && text("store_closed_message", "Message shown while closed")}
          </div>
        </section>
        <section className="space-y-4 rounded-xl border bg-card p-4">
          <h2 className="font-semibold">Payments</h2>
          {method("bkash", "bKash")}
          {method("nagad", "Nagad")}
          <div className="space-y-1">
            <Label htmlFor="payment_instructions">Payment instructions (shown to customers)</Label>
            <Textarea id="payment_instructions" rows={3} value={f.payment_instructions} onChange={(e) => set("payment_instructions", e.target.value)} />
          </div>
          {text("payment_window_hours", "Hours to pay before an order is cancelled (1–168)", { inputMode: "numeric" })}
        </section>
      </div>
      {errors.length > 0 && (
        <Alert variant="destructive" className="mt-4" role="alert">
          <AlertDescription>
            <ul className="list-disc pl-4">
              {errors.map((e) => (
                <li key={e}>{e}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      )}
      <Button className="mt-4" size="lg" onClick={() => void save()} disabled={busy}>
        {busy && <Loader2 className="size-4 animate-spin" aria-hidden />}
        Save settings
      </Button>
    </>
  );
}
