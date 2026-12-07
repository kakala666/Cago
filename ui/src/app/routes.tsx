// The route table. A new page adds a route here and an entry in nav.ts.
// Addresses live in the hash (#/machines/work): Wails' asset server does not
// fall back to index.html for unknown paths.
import {
  createHashHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  redirect,
  useNavigate,
  useParams,
  type RouterHistory,
} from "@tanstack/react-router";
import { HostCheckPage } from "../features/host-check";
import { IdentitiesPage } from "../features/identities";
import { MachinesPage } from "../features/machines";
import { SettingsPage } from "../features/settings";
import { useOpenTerminal } from "../features/terminal";
import { Catalog } from "../kit/catalog/Catalog";
import { Shell } from "./Shell";

const rootRoute = createRootRoute({ component: Outlet });

/** Every page but the catalog: inside the shell. */
const shellRoute = createRoute({ getParentRoute: () => rootRoute, id: "shell", component: Shell });

const indexRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "/",
  beforeLoad: () => {
    // eslint-disable-next-line @typescript-eslint/only-throw-error -- how TanStack Router redirects
    throw redirect({ to: "/machines" });
  },
});

const machinesRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "machines",
  component: MachinesRoute,
});

/** The selected Machine; machinesRoute shows it, so the list keeps its search and filter. */
const machineRoute = createRoute({ getParentRoute: () => machinesRoute, path: "$name" });

function MachinesRoute() {
  const { name } = useParams({ strict: false });
  const navigate = useNavigate();
  const openTerminal = useOpenTerminal();
  return (
    <MachinesPage
      selected={name}
      onOpenTerminal={openTerminal}
      onSelect={(next) => void navigate({ to: "/machines/$name", params: { name: next } })}
    />
  );
}

const identitiesRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "identities",
  component: IdentitiesRoute,
});

/** The selected Identity; identitiesRoute shows it. */
const identityRoute = createRoute({ getParentRoute: () => identitiesRoute, path: "$name" });

function IdentitiesRoute() {
  const { name } = useParams({ strict: false });
  const navigate = useNavigate();
  return (
    <IdentitiesPage
      selected={name}
      onSelect={(next) =>
        void (next === undefined
          ? navigate({ to: "/identities" })
          : navigate({ to: "/identities/$name", params: { name: next } }))
      }
      onOpenMachine={(machine) =>
        void navigate({ to: "/machines/$name", params: { name: machine } })
      }
    />
  );
}

const settingsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "settings",
  component: SettingsPage,
});

const hostCheckRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "host-check",
  component: HostCheckPage,
});

/** The component catalog, in development only (`pnpm dev`, `pnpm dev:fake`). */
const catalogRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "catalog",
  component: Catalog,
});

const routeTree = rootRoute.addChildren([
  shellRoute.addChildren([
    indexRoute,
    machinesRoute.addChildren([machineRoute]),
    identitiesRoute.addChildren([identityRoute]),
    hostCheckRoute,
    settingsRoute,
  ]),
  ...(import.meta.env.DEV ? [catalogRoute] : []),
]);

export function createAppRouter(history: RouterHistory = createHashHistory()) {
  return createRouter({ routeTree, history });
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
}
