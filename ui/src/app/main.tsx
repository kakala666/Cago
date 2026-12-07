import "../kit/tokens.css";
import "../kit/base.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { loadApi, queryKeys } from "../lib/api";
import { createI18n } from "../lib/i18n";
import { App, createQueryClient } from "./App";
import { createAppRouter } from "./routes";

const api = await loadApi();
const queryClient = createQueryClient();
// The language comes from the Go side, before anything shows.
const info = await queryClient.query({
  queryKey: queryKeys.appInfo,
  queryFn: () => api.app.info(),
});
const i18n = await createI18n(info.lang);
document.documentElement.lang = i18n.language;

const root = document.getElementById("root");
if (root === null) throw new Error("no #root in index.html");
createRoot(root).render(
  <StrictMode>
    <App api={api} i18n={i18n} queryClient={queryClient} router={createAppRouter()} />
  </StrictMode>,
);
