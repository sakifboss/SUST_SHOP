"use client";

import { LogOut, Menu } from "lucide-react";
import { useState } from "react";

import { Button } from "@/components/ui/button";
import { Sheet, SheetContent, SheetHeader, SheetTitle, SheetTrigger } from "@/components/ui/sheet";

import { useAdminSession } from "./AdminSession";
import { AdminNavLinks } from "./AdminSidebar";

export function AdminHeader() {
  const { admin, logout } = useAdminSession();
  const [open, setOpen] = useState(false);
  return (
    <header className="sticky top-0 z-30 flex h-14 items-center gap-3 border-b bg-background/95 px-4 backdrop-blur">
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetTrigger asChild>
          <Button variant="ghost" size="icon" className="lg:hidden" aria-label="Open menu">
            <Menu className="size-5" />
          </Button>
        </SheetTrigger>
        <SheetContent side="left" className="w-64 p-4">
          <SheetHeader className="px-0">
            <SheetTitle>Shop Admin</SheetTitle>
          </SheetHeader>
          <nav aria-label="Admin">
            <AdminNavLinks onNavigate={() => setOpen(false)} />
          </nav>
        </SheetContent>
      </Sheet>
      <span className="font-semibold lg:hidden">Shop Admin</span>
      <div className="ml-auto flex items-center gap-3">
        <span className="hidden text-sm text-muted-foreground sm:inline">
          {admin.full_name} <span className="text-xs">({admin.username})</span>
        </span>
        <Button variant="outline" size="sm" onClick={() => void logout()}>
          <LogOut className="size-4" aria-hidden /> Log out
        </Button>
      </div>
    </header>
  );
}
