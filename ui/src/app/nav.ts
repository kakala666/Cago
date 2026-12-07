// The navigation registry: one entry per page in the navigation rail and the
// Ctrl+K search. A new page adds an entry here and a route in routes.tsx.
import type { ParseKeys } from "i18next";
import {
  HostCheckIcon,
  IdentitiesIcon,
  MachinesIcon,
  SettingsIcon,
  TemplatesIcon,
  ToolsIcon,
  type Icon,
} from "../kit";

export interface NavEntry {
  id: string;
  /** The i18n key of its name. */
  labelKey: ParseKeys;
  icon: Icon;
  /** Its route's path; the entry is active anywhere under it. */
  to: string;
}

export const navEntries: readonly NavEntry[] = [
  { id: "machines", labelKey: "nav.machines", icon: MachinesIcon, to: "/machines" },
  { id: "identities", labelKey: "nav.identities", icon: IdentitiesIcon, to: "/identities" },
  { id: "templates", labelKey: "nav.templates", icon: TemplatesIcon, to: "/templates" },
  { id: "tools", labelKey: "nav.tools", icon: ToolsIcon, to: "/tools" },
  { id: "host-check", labelKey: "nav.hostCheck", icon: HostCheckIcon, to: "/host-check" },
  { id: "settings", labelKey: "nav.settings", icon: SettingsIcon, to: "/settings" },
];
