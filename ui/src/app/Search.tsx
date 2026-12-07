import { useNavigate } from "@tanstack/react-router";
import { CommandPalette, type PaletteGroup } from "../kit";
import { useIdentities, useMachines, useTemplates, useTools } from "../lib/api";
import { useTranslation } from "../lib/i18n";
import { navEntries } from "./nav";

/** Where an item of the search goes; its palette key is the address. */
type Target =
  | { to: string }
  | {
      to: "/machines/$name" | "/identities/$name" | "/templates/$name" | "/tools/$name";
      name: string;
    };

/**
 * Ctrl+K: the pages of the navigation registry and every Machine, Identity,
 * Template and Tool, to go to. It only goes somewhere; it does nothing to
 * what it finds. Mounted only while open, so its lists load when first used.
 */
export function Search({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const machines = useMachines().data ?? [];
  const identities = useIdentities().data ?? [];
  const templates = useTemplates().data?.templates ?? [];
  const tools = useTools().data?.tools ?? [];

  const targets = new Map<string, Target>();
  const named = (
    to: "/machines/$name" | "/identities/$name" | "/templates/$name" | "/tools/$name",
    name: string,
  ) => {
    const key = to.replace("$name", encodeURIComponent(name));
    targets.set(key, { to, name });
    return key;
  };

  const groups: PaletteGroup[] = [
    {
      key: "pages",
      label: t("search.pages"),
      items: navEntries.map((e) => {
        targets.set(e.to, { to: e.to });
        return { key: e.to, label: t(e.labelKey), kind: t("search.page") };
      }),
    },
    {
      key: "machines",
      label: t("nav.machines"),
      items: machines.map((m) => ({
        key: named("/machines/$name", m.name),
        label: m.name,
        detail: m.display,
        kind: t("search.machine"),
      })),
    },
    {
      key: "identities",
      label: t("nav.identities"),
      items: identities.map((i) => ({
        key: named("/identities/$name", i.name),
        label: i.name,
        kind: t("search.identity"),
      })),
    },
    {
      key: "templates",
      label: t("nav.templates"),
      items: templates.map((x) => ({
        key: named("/templates/$name", x.name),
        label: x.name,
        kind: t("search.template"),
      })),
    },
    {
      key: "tools",
      label: t("nav.tools"),
      items: tools.map((x) => ({
        key: named("/tools/$name", x.name),
        label: x.name,
        kind: t("search.tool"),
      })),
    },
  ];

  return (
    <CommandPalette
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      label={t("search.label")}
      placeholder={t("search.placeholder")}
      empty={t("search.empty")}
      groups={groups}
      onChoose={(key) => {
        const target = targets.get(key);
        if (target === undefined) return;
        void ("name" in target
          ? navigate({ to: target.to, params: { name: target.name } })
          : navigate({ to: target.to }));
      }}
    />
  );
}
