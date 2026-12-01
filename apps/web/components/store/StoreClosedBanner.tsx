import { Store as StoreIcon } from "lucide-react";
import { useTranslations } from "next-intl";

export function StoreClosedBanner({ message }: { message: string | null }) {
  const t = useTranslations("storeClosed");
  return (
    <div role="status" className="bg-amber-100 text-amber-950">
      <div className="mx-auto flex max-w-7xl items-start gap-2 px-4 py-2 text-sm">
        <StoreIcon className="mt-0.5 size-4 shrink-0" aria-hidden />
        <p>
          <strong className="font-semibold">{t("title")}</strong> {message || t("body")}
        </p>
      </div>
    </div>
  );
}
