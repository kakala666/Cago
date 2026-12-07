import type { ReactNode } from "react";
import {
  AddIcon,
  Button,
  Callout,
  CellGroup,
  CodeBlock,
  DetailPage,
  DetailSection,
  EmptyState,
  Facts,
  Tag,
  type Fact,
} from "../../kit";
import {
  EgressMode,
  ImageKind,
  useTemplateConfig,
  useWritesBlocked,
  type TemplateConfig,
  type TemplateRow,
} from "../../lib/api";
import { useDescription, useTranslation } from "../../lib/i18n";

export interface TemplatePageProps {
  name: string | undefined;
  templates: TemplateRow[] | undefined;
  onNewMachine: (template: string) => void;
}

/** The selected Template as one page: what a Machine made from it gets. */
export function TemplatePage({ name, templates, onNewMachine }: TemplatePageProps) {
  const { t } = useTranslation();
  if (name === undefined) return <EmptyState title={t("templates.selectHint")} />;
  if (templates === undefined) return null;
  const row = templates.find((x) => x.name === name);
  if (!row) return <EmptyState title={t("templates.notFound", { name })} />;
  return <Page key={row.name} row={row} onNewMachine={onNewMachine} />;
}

function Page({ row, onNewMachine }: { row: TemplateRow; onNewMachine: (t: string) => void }) {
  const { t } = useTranslation();
  const describe = useDescription();
  const config = useTemplateConfig(row.name);
  const writesBlocked = useWritesBlocked();
  const description = describe(row.description, row.descriptionZh);

  let body;
  if (config.isError) {
    body = (
      <Callout tone="error" title={t("templates.detail.loadFailed")}>
        {config.error.message}
      </Callout>
    );
  } else if (config.isSuccess) {
    body = (
      <>
        <DetailSection id="settings" title={t("templates.detail.settings")}>
          <p>{t("templates.detail.settingsHint")}</p>
          <Facts items={settingsFacts(t, config.data)} />
        </DetailSection>
        <DetailSection id="file" title={t("templates.detail.file")}>
          <CodeBlock label={t("templates.detail.file")}>{config.data.yaml}</CodeBlock>
        </DetailSection>
      </>
    );
  }

  return (
    <DetailPage
      title={row.name}
      subtitle={description === "" ? undefined : description}
      aside={row.builtIn ? <Tag>{t("templates.builtIn")}</Tag> : undefined}
      actions={
        <Button
          icon={<AddIcon size="sm" />}
          disabled={writesBlocked}
          onClick={() => {
            onNewMachine(row.name);
          }}
        >
          {t("templates.newMachine")}
        </Button>
      }
      index={
        config.isSuccess
          ? [
              { id: "settings", label: t("templates.detail.settings") },
              { id: "file", label: t("templates.detail.file") },
            ]
          : undefined
      }
      indexLabel={t("templates.detail.indexLabel")}
    >
      {body}
    </DetailPage>
  );
}

type T = ReturnType<typeof useTranslation>["t"];

/**
 * The machine.yaml paths each fact shows; a fact is the Template's own when
 * the Template sets any of them, and a default otherwise.
 */
const factFields = {
  cpus: ["resources.cpus"],
  memory: ["resources.memory"],
  disk: ["resources.disk"],
  image: ["image"],
  identity: ["identity"],
  egress: ["egress.mode", "egress.proxy"],
  hostAccess: ["hostAccess"],
  defaultTools: ["defaultTools"],
  tools: ["tools"],
  ports: ["portForwards"],
  mounts: ["mounts"],
} as const;

const shownFields: readonly string[] = Object.values(factFields).flat();

function settingsFacts(t: T, c: TemplateConfig): Fact[] {
  const m = c.machine;
  const list = (items: string[]) =>
    items.length === 0 ? t("machines.overview.none") : items.join(t("machines.overview.separator"));
  const fact = (key: keyof typeof factFields, label: string, value: ReactNode): Fact => {
    const own = factFields[key].some((f) => c.setFields.includes(f));
    return {
      label,
      value: (
        <CellGroup>
          <span>{value}</span>
          {own ? (
            <Tag tone="accent">{t("templates.detail.fromTemplate")}</Tag>
          ) : (
            <Tag>{t("templates.detail.default")}</Tag>
          )}
        </CellGroup>
      ),
    };
  };
  const facts = [
    fact("cpus", t("templates.detail.cpus"), String(m.resources.cpus)),
    fact("memory", t("templates.detail.memory"), m.resources.memory),
    fact("disk", t("templates.detail.disk"), m.resources.disk),
    fact(
      "image",
      t("machines.overview.image"),
      t(
        m.image === ImageKind.ImageMinimal
          ? "machines.overview.imageMinimal"
          : "machines.overview.imageGolden",
      ),
    ),
    fact("identity", t("templates.detail.identity"), m.identity ?? t("machines.overview.none")),
    fact("egress", t("machines.overview.egress"), egressText(t, c)),
    fact(
      "hostAccess",
      t("machines.overview.hostAccess"),
      m.hostAccess.length === 0
        ? t("machines.overview.hostAccessOff")
        : t("machines.overview.hostAccessPorts", { ports: list(m.hostAccess.map(String)) }),
    ),
    fact(
      "defaultTools",
      t("templates.detail.defaultTools"),
      m.defaultTools ? t("templates.detail.yes") : t("templates.detail.no"),
    ),
    fact(
      "tools",
      t("machines.overview.tools"),
      list(m.tools.map((x) => (x.version ? `${x.name} ${x.version}` : x.name))),
    ),
    fact(
      "ports",
      t("templates.detail.ports"),
      list(
        m.ports.map((p) =>
          p.protocol === "udp" ? `${String(p.guestPort)}/udp` : String(p.guestPort),
        ),
      ),
    ),
    fact(
      "mounts",
      t("templates.detail.mounts"),
      list(m.mounts.map((x) => `${x.host} → ${x.target}`)),
    ),
  ];
  // What else it sets, shown only in its file.
  const others = c.setFields.filter((f) => !shownFields.includes(f));
  if (others.length > 0) {
    facts.push({ label: t("templates.detail.others"), value: others.join(", ") });
  }
  return facts;
}

function egressText(t: T, c: TemplateConfig): string {
  switch (c.machine.egress.mode) {
    case EgressMode.EgressProxy:
      return t("machines.overview.egressProxy", { proxy: c.machine.egress.proxy ?? "" });
    case EgressMode.EgressOffline:
      return t("machines.overview.egressOffline");
    default:
      return t("machines.overview.egressDirect");
  }
}
