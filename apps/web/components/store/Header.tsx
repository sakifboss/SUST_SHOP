import Image from "next/image";
import Link from "next/link";
import { Suspense } from "react";

import type { Category, Store } from "@/types/api";

import { CartDrawer } from "./CartDrawer";
import { LanguageSwitcher } from "./LanguageSwitcher";
import { Navbar } from "./Navbar";
import { SearchBar } from "./SearchBar";

export function Header({ store, categories }: { store: Store; categories: Category[] }) {
  return (
    <header className="sticky top-0 z-40 border-b bg-background/95 backdrop-blur supports-[backdrop-filter]:bg-background/80">
      <div className="mx-auto flex max-w-7xl flex-wrap items-center gap-x-3 gap-y-2 px-4 py-3">
        <Link href="/" className="flex shrink-0 items-center gap-2 font-semibold tracking-tight">
          {store.logo_url ? (
            <Image src={store.logo_url} alt="" width={32} height={32} className="size-8 rounded-md object-cover" />
          ) : (
            <span className="flex size-8 items-center justify-center rounded-md bg-primary text-sm text-primary-foreground" aria-hidden>
              {store.business_name.slice(0, 1).toUpperCase()}
            </span>
          )}
          <span className="max-w-[10rem] truncate text-lg sm:max-w-none">{store.business_name}</span>
        </Link>
        <div className="ml-auto flex items-center gap-1 sm:order-last">
          <LanguageSwitcher />
          <CartDrawer />
        </div>
        <Suspense fallback={<div className="h-10 w-full sm:flex-1" />}>
          <SearchBar className="order-last sm:order-none sm:mx-4 sm:max-w-xl sm:flex-1" />
        </Suspense>
      </div>
      <Navbar categories={categories} />
    </header>
  );
}
