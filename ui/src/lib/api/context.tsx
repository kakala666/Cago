import { useQuery } from "@tanstack/react-query";
import { createContext, useContext, type ReactNode } from "react";
import type { Api } from "./types";

const ApiContext = createContext<Api | null>(null);

/** Makes api the one the components below use: the real one, or a fake. */
export function ApiProvider({ api, children }: { api: Api; children: ReactNode }) {
  return <ApiContext value={api}>{children}</ApiContext>;
}

export function useApi(): Api {
  const api = useContext(ApiContext);
  if (api === null) throw new Error("useApi outside ApiProvider");
  return api;
}

/**
 * The query keys of cagod's state in the TanStack Query cache. Events (later)
 * change these entries directly; "reload" invalidates them all.
 */
export const queryKeys = {
  appInfo: ["appInfo"] as const,
  cagod: ["cagod"] as const,
  machines: ["machines"] as const,
  settings: ["settings"] as const,
};

/** The UI's language and version. */
export function useAppInfo() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.appInfo, queryFn: () => api.app.info() });
}

/** How connecting to cagod ended; pending while it starts. */
export function useCagodStatus() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.cagod, queryFn: () => api.app.cagod() });
}

export function useMachines() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.machines, queryFn: () => api.machines.list() });
}

/** Cago's own settings. */
export function useSettings() {
  const api = useApi();
  return useQuery({ queryKey: queryKeys.settings, queryFn: () => api.settings.get() });
}
