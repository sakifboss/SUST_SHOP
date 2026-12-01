import { getTranslations } from "next-intl/server";

export default async function HomePage() {
  const t = await getTranslations("home");
  return (
    <main className="mx-auto flex min-h-dvh max-w-3xl flex-col items-center justify-center gap-3 px-4 text-center">
      <h1 className="text-3xl font-semibold tracking-tight">{t("placeholderTitle")}</h1>
      <p className="text-muted-foreground">{t("placeholderBody")}</p>
    </main>
  );
}
