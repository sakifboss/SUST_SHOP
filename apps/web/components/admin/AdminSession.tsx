"use client";

import { Loader2 } from "lucide-react";
import { usePathname, useRouter } from "next/navigation";
import { createContext, useCallback, useContext, useEffect, useState } from "react";

import { adminApi, setCsrfToken } from "@/lib/admin-api";
import { isApiError } from "@/lib/api-client";
import type { AdminSession, AdminUser } from "@/types/admin";

interface SessionContextValue {
  admin: AdminUser;
  logout: () => Promise<void>;
}

const SessionContext = createContext<SessionContextValue | null>(null);

export function useAdminSession(): SessionContextValue {
  const ctx = useContext(SessionContext);
  if (!ctx) throw new Error("useAdminSession must be used inside <AdminSessionProvider>");
  return ctx;
}

/** Auth guard for the admin panel: loads /auth/me (and the CSRF token) or redirects to the login page. */
export function AdminSessionProvider({ children }: { children: React.ReactNode }) {
  const router = useRouter();
  const pathname = usePathname();
  const [admin, setAdmin] = useState<AdminUser | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    let alive = true;
    adminApi
      .get<AdminSession>("/auth/me")
      .then((s) => {
        if (!alive) return;
        setCsrfToken(s.csrf_token);
        setAdmin(s.admin);
      })
      .catch((e: unknown) => {
        if (!alive) return;
        if (isApiError(e) && e.status === 401) {
          router.replace(`/admin/login?next=${encodeURIComponent(pathname)}`);
        } else {
          setFailed(true);
        }
      });
    return () => {
      alive = false;
    };
    // Only on mount: navigation inside the panel keeps the session.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const logout = useCallback(async () => {
    try {
      await adminApi.post("/auth/logout");
    } catch {
      // Even if the server call fails, forget the session locally.
    } finally {
      setCsrfToken(null);
      router.replace("/admin/login");
    }
  }, [router]);

  if (failed) {
    return <p className="p-8 text-center text-destructive">The admin API is not reachable. Please try again.</p>;
  }
  if (!admin) {
    return (
      <div className="flex min-h-dvh items-center justify-center text-muted-foreground">
        <Loader2 className="size-6 animate-spin" aria-label="Loading" />
      </div>
    );
  }
  return <SessionContext.Provider value={{ admin, logout }}>{children}</SessionContext.Provider>;
}
