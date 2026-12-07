// The navigation registry: one entry per page in the navigation rail (and,
// later, Ctrl+K). A new page adds an entry here and a route in routes.tsx.
import type { ParseKeys } from "i18next";
import { HostCheckIcon, MachinesIcon, SettingsIcon, type Icon } from "../kit";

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
  { id: "host-check", labelKey: "nav.hostCheck", icon: HostCheckIcon, to: "/host-check" },
  { id: "settings", labelKey: "nav.settings", icon: SettingsIcon, to: "/settings" },
];
