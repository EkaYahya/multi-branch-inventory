import { useCallback, useEffect, useState } from "react";
import { ApiError, api } from "./inventory";

export interface Resource<T> {
  data?: T;
  error?: string;
  loading: boolean;
  refresh: () => void;
}

export function useResource<T>(path: string, token: string, onExpired: () => void) {
  const [state, setState] = useState<{ data?: T; error?: string; loading: boolean }>({ loading: true });
  const [revision, setRevision] = useState(0);
  const refresh = useCallback(() => setRevision((value) => value + 1), []);

  useEffect(() => {
    const controller = new AbortController();
    setState((current) => ({ data: current.data, loading: true }));
    api<T>(path, token, { signal: controller.signal }).then(
      (data) => {
        if (!controller.signal.aborted) setState({ data, loading: false });
      },
      (reason: Error) => {
        if (controller.signal.aborted) return;
        if (reason instanceof ApiError && reason.status === 401) onExpired();
        setState((current) => ({ data: current.data, error: reason.message, loading: false }));
      },
    );
    return () => controller.abort();
  }, [path, token, revision, onExpired]);

  const setData = (data: T) => setState({ data, loading: false });
  return { ...state, refresh, setData };
}
