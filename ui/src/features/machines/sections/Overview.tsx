import { Facts } from "../../../kit";
import { EgressMode, ImageKind, type MachineDetail } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import type { MachineSection, SectionProps } from "./types";

function Overview({ detail: d }: SectionProps) {
  const { t } = useTranslation();
  const list = (items: string[]) => items.join(t("machines.overview.separator"));
  return (
    <Facts
      items={[
        {
          label: t("machines.overview.resources"),
          value: t("machines.overview.resourcesValue", {
            cpus: d.resources.cpus,
            memory: d.resources.memory,
          }),
        },
        { label: t("machines.overview.disk"), value: d.resources.disk },
        { label: t("machines.overview.image"), value: t(imageKey(d.image)) },
        {
          label: t("machines.overview.identity"),
          value: d.identity ?? t("machines.overview.none"),
        },
        { label: t("machines.overview.egress"), value: egressText(d, t) },
        {
          label: t("machines.overview.hostAccess"),
          value:
            d.hostAccess.length === 0
              ? t("machines.overview.hostAccessOff")
              : t("machines.overview.hostAccessPorts", { ports: list(d.hostAccess.map(String)) }),
        },
        { label: t("machines.overview.tools"), value: toolsText(d, t, list) },
      ]}
    />
  );
}

type T = ReturnType<typeof useTranslation>["t"];

function imageKey(image: ImageKind) {
  return image === ImageKind.ImageMinimal
    ? "machines.overview.imageMinimal"
    : "machines.overview.imageGolden";
}

function egressText(d: MachineDetail, t: T): string {
  switch (d.egress.mode) {
    case EgressMode.EgressProxy:
      return t("machines.overview.egressProxy", { proxy: d.egress.proxy ?? "" });
    case EgressMode.EgressOffline:
      return t("machines.overview.egressOffline");
    default:
      return t("machines.overview.egressDirect");
  }
}

function toolsText(d: MachineDetail, t: T, list: (items: string[]) => string): string {
  const chosen = list(d.tools.map((x) => (x.version ? `${x.name} ${x.version}` : x.name)));
  if (d.defaultTools) {
    return chosen === ""
      ? t("machines.overview.toolsDefault")
      : t("machines.overview.toolsDefaultAnd", { tools: chosen });
  }
  return chosen === "" ? t("machines.overview.none") : chosen;
}

export const overview: MachineSection = {
  id: "overview",
  title: "machines.sections.overview",
  Component: Overview,
};
