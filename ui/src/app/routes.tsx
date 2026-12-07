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
  useSearch,
  type RouterHistory,
} from "@tanstack/react-router";
import { useEffect, useState } from "react";
import { HostCheckPage } from "../features/host-check";
import { IdentitiesPage } from "../features/identities";
import { MachinesPage } from "../features/machines";
import { SettingsPage } from "../features/settings";
import { TemplatesPage } from "../features/templates";
import { ToolsPage } from "../features/tools";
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

/**
 * The machines page's search: newMachine opens the new-machine wizard with
 * that Template chosen ("" for none).
 */
interface MachinesSearch {
  newMachine?: string;
}

const machinesRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "machines",
  component: MachinesRoute,
  validateSearch: (search: Record<string, unknown>): MachinesSearch =>
    typeof search.newMachine === "string" ? { newMachine: search.newMachine } : {},
});

/** The selected Machine; machinesRoute shows it, so the list keeps its search and filter. */
const machineRoute = createRoute({ getParentRoute: () => machinesRoute, path: "$name" });

function MachinesRoute() {
  const { name } = useParams({ strict: false });
  const { newMachine: asked } = useSearch({ from: machinesRoute.id });
  const navigate = useNavigate();
  const openTerminal = useOpenTerminal();
  // The Template the wizard is open with; undefined while it is closed.
  const [wizard, setWizard] = useState<string | undefined>(undefined);
  // The address asks for the wizard: open it once, and stop asking, so that
  // going back or reloading does not open it again.
  const [handled, setHandled] = useState<string | undefined>(undefined);
  if (asked !== handled) {
    setHandled(asked);
    if (asked !== undefined) setWizard(asked);
  }
  useEffect(() => {
    if (asked !== undefined) void navigate({ to: ".", search: {}, replace: true });
  }, [asked, navigate]);
  return (
    <MachinesPage
      selected={name}
      onOpenTerminal={openTerminal}
      onSelect={(next) =>
        void (next === undefined
          ? navigate({ to: "/machines" })
          : navigate({ to: "/machines/$name", params: { name: next } }))
      }
      newMachine={wizard}
      onNewMachine={setWizard}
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

const templatesRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "templates",
  component: TemplatesRoute,
});

/** The selected Template; templatesRoute shows it. */
const templateRoute = createRoute({ getParentRoute: () => templatesRoute, path: "$name" });

function TemplatesRoute() {
  const { name } = useParams({ strict: false });
  const navigate = useNavigate();
  return (
    <TemplatesPage
      selected={name}
      onSelect={(next) => void navigate({ to: "/templates/$name", params: { name: next } })}
      // The wizard (#30) opens on the machines page from this search.
      onNewMachine={(template) =>
        void navigate({ to: "/machines", search: { newMachine: template } })
      }
    />
  );
}

const toolsRoute = createRoute({
  getParentRoute: () => shellRoute,
  path: "tools",
  component: ToolsRoute,
});

/** The selected Tool; toolsRoute shows it. */
const toolRoute = createRoute({ getParentRoute: () => toolsRoute, path: "$name" });

function ToolsRoute() {
  const { name } = useParams({ strict: false });
  const navigate = useNavigate();
  return (
    <ToolsPage
      selected={name}
      onSelect={(next) => void navigate({ to: "/tools/$name", params: { name: next } })}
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
    templatesRoute.addChildren([templateRoute]),
    toolsRoute.addChildren([toolRoute]),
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
