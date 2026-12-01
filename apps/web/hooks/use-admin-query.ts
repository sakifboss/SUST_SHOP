"use client";

import { useCallback, useEffect, useState } from "react";

import { isApiError, type PageMeta } from "@/lib/api-client";

export interface QueryState<T> {
  data: T | null;
  meta: PageMeta | null;
  loading: boolean;
  error: string | null;
  reload: () => void;
}

interface Loaded<T> {
  key: string | null;
  data: T | null;
  meta: PageMeta | null;
  error: string | null;
}

/**
 * Loads data with `load` whenever `key` changes (or reload() is called).
 * While a new request runs, the previous data stays visible and `loading` is true.
 */
export function useAdminQuery<T>(key: string, load: () => Promise<T>): QueryState<T>;
export function useAdminQuery<T>(key: string, load: () => Promise<{ data: T; meta: PageMeta }>, paged: true): QueryState<T>;
export function useAdminQuery<T>(key: string, load: () => Promise<unknown>, paged = false): QueryState<T> {
  const [tick, setTick] = useState(0);
  const requestKey = `${key}#${tick}`;
  const [state, setState] = useState<Loaded<T>>({ key: null, data: null, meta: null, error: null });
  const reload = useCallback(() => setTick((n) => n + 1), []);

  useEffect(() => {
    let alive = true;
    load()
      .then((res) => {
        if (!alive) return;
        if (paged) {
          const p = res as { data: T; meta: PageMeta };
          setState({ key: requestKey, data: p.data, meta: p.meta, error: null });
        } else {
          setState({ key: requestKey, data: res as T, meta: null, error: null });
        }
      })
      .catch((e: unknown) => {
        if (!alive) return;
        setState((s) => ({ ...s, key: requestKey, error: isApiError(e) ? e.message : "Could not load data." }));
      });
    return () => {
      alive = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- requestKey describes the request
  }, [requestKey]);

  return { data: state.data, meta: state.meta, error: state.error, loading: state.key !== requestKey, reload };
}
