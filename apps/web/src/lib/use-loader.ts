"use client";

import { useEffect, useReducer, useState } from "react";

type Loaded<T> = { load: () => Promise<T>; version: number; data: T | undefined };

/**
 * Loads a client screen's data and loads it again when `load` changes (a
 * `useCallback` over the screen's filters) or when `reload()` is called.
 *
 * State is set only in the promise callback, never synchronously inside the
 * effect (react-hooks/set-state-in-effect), and an answer that arrives after
 * a newer request started is dropped, so a slow page-1 answer cannot replace
 * page 2. `loading` is true until the current request answers; the previous
 * data stays meanwhile. `load` should handle its own errors; if it throws,
 * `fallback` is shown.
 */
export function useLoader<T>(load: () => Promise<T>, fallback: T) {
  const [version, reload] = useReducer((n: number) => n + 1, 0);
  const [state, setState] = useState<Loaded<T> | null>(null);

  useEffect(() => {
    let active = true;
    load()
      .catch(() => undefined)
      .then((data) => {
        if (active) setState({ load, version, data });
      });
    return () => {
      active = false;
    };
  }, [load, version]);

  const loading = state === null || state.load !== load || state.version !== version;
  const data = state === null || state.data === undefined ? fallback : state.data;
  return { data, loading, reload };
}

/** One page of a paged admin list. */
export type Page<T> = { items: T[]; total: number };

export const EMPTY_PAGE: Page<never> = { items: [], total: 0 };
