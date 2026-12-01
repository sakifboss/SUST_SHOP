"use client";

import { zodResolver } from "@hookform/resolvers/zod";
import { Loader2 } from "lucide-react";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { useForm } from "react-hook-form";
import { z } from "zod";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldError, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { adminApi, setCsrfToken } from "@/lib/admin-api";
import { isApiError } from "@/lib/api-client";
import type { AdminSession } from "@/types/admin";

export const loginSchema = z.object({
  login: z.string().trim().min(1, "Enter your email or username.").max(254),
  password: z.string().min(1, "Enter your password.").max(256),
});
type LoginValues = z.infer<typeof loginSchema>;

/** Only allow redirects to admin pages (no open redirect). */
export function safeNext(next: string | null): string {
  return next && /^\/admin(\/[A-Za-z0-9\-_/]*)?$/.test(next) && !next.startsWith("/admin/login") ? next : "/admin";
}

export function LoginForm() {
  const router = useRouter();
  const params = useSearchParams();
  const [error, setError] = useState<string | null>(null);
  const { register, handleSubmit, formState } = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { login: "", password: "" },
  });

  const onSubmit = async (values: LoginValues) => {
    setError(null);
    try {
      const session = await adminApi.post<AdminSession>("/auth/login", values);
      setCsrfToken(session.csrf_token);
      router.replace(safeNext(params.get("next")));
    } catch (e) {
      if (!isApiError(e)) return setError("Something went wrong. Please try again.");
      if (e.code === "INVALID_CREDENTIALS") return setError("Wrong email/username or password.");
      if (e.code === "ACCOUNT_LOCKED") return setError("Too many failed attempts. Try again in 15 minutes.");
      if (e.code === "RATE_LIMITED") return setError("Too many login attempts. Please wait a minute.");
      if (e.status === 0) return setError("The server is not reachable. Check your connection.");
      setError(e.message);
    }
  };

  return (
    <form onSubmit={handleSubmit(onSubmit)} noValidate className="space-y-5">
      <FieldGroup>
        <Field data-invalid={!!formState.errors.login}>
          <FieldLabel htmlFor="login">Email or username</FieldLabel>
          <Input id="login" autoComplete="username" autoFocus aria-invalid={!!formState.errors.login} {...register("login")} />
          <FieldError>{formState.errors.login?.message}</FieldError>
        </Field>
        <Field data-invalid={!!formState.errors.password}>
          <FieldLabel htmlFor="password">Password</FieldLabel>
          <Input id="password" type="password" autoComplete="current-password" aria-invalid={!!formState.errors.password} {...register("password")} />
          <FieldError>{formState.errors.password?.message}</FieldError>
        </Field>
      </FieldGroup>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      <Button type="submit" className="w-full" size="lg" disabled={formState.isSubmitting}>
        {formState.isSubmitting && <Loader2 className="size-4 animate-spin" aria-hidden />}
        Log in
      </Button>
    </form>
  );
}
