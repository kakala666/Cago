import { CellStack, Facts, Meter } from "../../../kit";
import { EgressMode, ImageKind, type MachineDetail, type MachineRow } from "../../../lib/api";
import { formatBytes } from "../../../lib/format";
import { useTranslation } from "../../../lib/i18n";
import type { MachineSection, SectionProps } from "./types";

function Overview({ machine: m, detail: d }: SectionProps) {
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
        { label: t("machines.overview.disk"), value: <DiskUse machine={m} detail={d} t={t} /> },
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

/**
 * The disk's size and the space the Machine takes, Snapshots included, as
 * a bar that shows when it takes more than the size. Unknown, from a cagod
 * that does not say, is not 0.
 */
function DiskUse({
  machine: m,
  detail: d,
  t,
}: {
  machine: MachineRow;
  detail: MachineDetail;
  t: T;
}) {
  const size = m.diskSize ? formatBytes(m.diskSize) : d.resources.disk;
  if (m.diskUsed == null || !m.diskSize) {
    return t("machines.overview.diskUsedUnknown", { size });
  }
  const text = t("machines.overview.diskUsed", {
    used: formatBytes(m.diskUsed),
    size,
    percent: Math.round((m.diskUsed / m.diskSize) * 100),
  });
  return (
    <CellStack>
      <span>{text}</span>
      <Meter
        label={t("machines.overview.diskMeter")}
        value={m.diskUsed}
        max={m.diskSize}
        valueText={text}
      />
    </CellStack>
  );
}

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
