import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import type { i18n as I18n } from "i18next";
import { useEffect } from "react";
import { TerminalsProvider } from "../features/terminal";
import { ToastProvider } from "../kit";
import { ApiProvider, useAppInfo, type Api } from "../lib/api";
import { subscribeEvents } from "../lib/events";
import { I18nextProvider } from "../lib/i18n";
import type { createAppRouter } from "./routes";

/**
 * cagod's state is cached until an event changes it, so queries never go
 * stale on their own; failures show at once instead of retrying.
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

/**
 * Keeps the UI's texts in the language the Go side says, which switches when
 * the user chooses another (docs/ARCHITECTURE.md §9).
 */
function FollowLanguage({ i18n }: { i18n: I18n }) {
  const lang = useAppInfo().data?.lang;
  useEffect(() => {
    if (lang === undefined || lang === i18n.language) return;
    void i18n.changeLanguage(lang).then(() => {
      document.documentElement.lang = i18n.language;
    });
  }, [lang, i18n]);
  return null;
}

/** The whole UI, on the given Api, texts, cache and router. */
export function App({ api, i18n, queryClient, router }: AppProps) {
  useEffect(() => subscribeEvents(api, queryClient), [api, queryClient]);
  return (
    <ApiProvider api={api}>
      <QueryClientProvider client={queryClient}>
        <I18nextProvider i18n={i18n}>
          <FollowLanguage i18n={i18n} />
          <ToastProvider>
            <TerminalsProvider>
              <RouterProvider router={router} />
            </TerminalsProvider>
          </ToastProvider>
        </I18nextProvider>
      </QueryClientProvider>
    </ApiProvider>
  );
}
