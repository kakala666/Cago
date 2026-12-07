// Renders the whole UI on the fake Api at an address, as tests of pages need.
// fake plays cagod.
import { createMemoryHistory } from "@tanstack/react-router";
import { render } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { App, createQueryClient } from "../app/App";
import { createAppRouter } from "../app/routes";
import { createFake, type FakeOptions } from "../lib/api";
import { createI18n } from "../lib/i18n";

export async function renderApp(path: string, opts: FakeOptions = {}) {
  const { api, control } = createFake(opts);
  // As main.tsx: in the language the Go side says.
  const i18n = await createI18n((await api.app.info()).lang);
  const history = createMemoryHistory({ initialEntries: [path] });
  const router = createAppRouter(history);
  const user = userEvent.setup();
  const result = render(
    <App api={api} i18n={i18n} queryClient={createQueryClient()} router={router} />,
  );
  return { ...result, user, history, fake: control };
}
