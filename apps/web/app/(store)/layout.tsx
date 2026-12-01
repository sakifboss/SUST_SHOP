import { Toaster } from "@/components/ui/sonner";
import { Footer } from "@/components/store/Footer";
import { Header } from "@/components/store/Header";
import { StoreClosedBanner } from "@/components/store/StoreClosedBanner";
import { WhatsAppButton } from "@/components/store/WhatsAppButton";
import { getCategories, getStore } from "@/services/catalog";

export default async function StoreLayout({ children }: { children: React.ReactNode }) {
  const [store, categories] = await Promise.all([getStore(), getCategories()]);
  return (
    <div className="flex min-h-dvh flex-col">
      {!store.store_open && <StoreClosedBanner message={store.store_closed_message} />}
      <Header store={store} categories={categories} />
      <main id="main" className="flex-1">
        {children}
      </main>
      <Footer store={store} categories={categories} />
      <WhatsAppButton number={store.whatsapp_number} />
      <Toaster position="top-center" richColors closeButton />
    </div>
  );
}
