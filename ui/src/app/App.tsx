import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import type { i18n as I18n } from "i18next";
import { ApiProvider, type Api } from "../lib/api";
import { I18nextProvider } from "../lib/i18n";
import type { createAppRouter } from "./routes";

/**
 * cagod's state is cached until an event changes it (later), so queries
 * never go stale on their own; failures show at once instead of retrying.
 */
export function createQueryClient(): QueryClient {
  return new QueryClient({ defaultOptions: { queries: { staleTime: Infinity, retry: false } } });
}

export interface AppProps {
  api: Api;
  i18n: I18n;
  queryClient: QueryClient;
  router: ReturnType<typeof createAppRouter>;
}

/** The whole UI, on the given Api, texts, cache and router. */
export function App({ api, i18n, queryClient, router }: AppProps) {
  return (
    <ApiProvider api={api}>
      <QueryClientProvider client={queryClient}>
        <I18nextProvider i18n={i18n}>
          <RouterProvider router={router} />
        </I18nextProvider>
      </QueryClientProvider>
    </ApiProvider>
  );
}
