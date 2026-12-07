import {
  Button,
  Callout,
  CellGroup,
  DetailPage,
  DetailSection,
  EmptyState,
  Facts,
  Table,
  Tag,
  MachinesIcon,
} from "../../kit";
import {
  ToolSource,
  useToolDetail,
  type ToolDetail,
  type ToolMachine,
  type ToolRow,
} from "../../lib/api";
import { useDescription, useTranslation } from "../../lib/i18n";

export interface ToolPageProps {
  name: string | undefined;
  tools: ToolRow[] | undefined;
  onOpenMachine: (name: string) => void;
}

/** The selected Tool as one page: what it is, and the Machines that get it. */
export function ToolPage({ name, tools, onOpenMachine }: ToolPageProps) {
  const { t } = useTranslation();
  if (name === undefined) return <EmptyState title={t("tools.selectHint")} />;
  if (tools === undefined) return null;
  const row = tools.find((x) => x.name === name);
  if (!row) return <EmptyState title={t("tools.notFound", { name })} />;
  return <Page key={row.name} row={row} onOpenMachine={onOpenMachine} />;
}

type T = ReturnType<typeof useTranslation>["t"];

function Page({ row, onOpenMachine }: { row: ToolRow; onOpenMachine: (name: string) => void }) {
  const { t } = useTranslation();
  const describe = useDescription();
  const detail = useToolDetail(row.name);
  const description = describe(row.description, row.descriptionZh);

  let machines;
  if (detail.isError) {
    machines = (
      <Callout tone="error" title={t("tools.detail.loadFailed")}>
        {detail.error.message}
      </Callout>
    );
  } else if (detail.isSuccess) {
    machines = <Machines t={t} detail={detail.data} onOpenMachine={onOpenMachine} />;
  }

  return (
    <DetailPage
      title={row.name}
      subtitle={description === "" ? undefined : description}
      aside={
        <CellGroup>
          {row.default && <Tag>{t("tools.default")}</Tag>}
          {row.preinstalled && <Tag>{t("tools.preinstalled")}</Tag>}
        </CellGroup>
      }
      index={[
        { id: "about", label: t("tools.detail.about") },
        { id: "machines", label: t("tools.detail.machines") },
      ]}
      indexLabel={t("tools.detail.indexLabel")}
    >
      <DetailSection id="about" title={t("tools.detail.about")}>
        <Facts items={aboutFacts(t, row)} />
      </DetailSection>
      <DetailSection id="machines" title={t("tools.detail.machines")}>
        {machines}
      </DetailSection>
    </DetailPage>
  );
}

function aboutFacts(t: T, row: ToolRow) {
  const separator = t("machines.overview.separator");
  const versions = row.versions.map((v, i) =>
    i === 0 ? t("tools.detail.defaultVersion", { version: v }) : v,
  );
  return [
    {
      label: t("tools.detail.versions"),
      value: versions.length === 0 ? t("tools.detail.versionsNone") : versions.join(separator),
    },
    {
      label: t("tools.detail.requires"),
      value:
        row.requires.length === 0 ? t("tools.detail.requiresNone") : row.requires.join(separator),
    },
    {
      label: t("tools.detail.default"),
      value: row.default ? t("tools.detail.defaultYes") : t("tools.detail.defaultNo"),
    },
    {
      label: t("tools.detail.preinstalled"),
      value: row.preinstalled
        ? t("tools.detail.preinstalledYes")
        : t("tools.detail.preinstalledNo"),
    },
    {
      label: t("tools.detail.updatable"),
      value: row.updatable ? t("tools.detail.updatableYes") : t("tools.detail.updatableNo"),
    },
    {
      label: t("tools.detail.source"),
      value: row.builtIn ? t("tools.detail.sourceBuiltIn") : t("tools.detail.sourceUser"),
    },
  ];
}

function sourceKey(s: ToolSource) {
  switch (s) {
    case ToolSource.ToolDefault:
      return "tools.sources.default";
    case ToolSource.ToolDependency:
      return "tools.sources.dependency";
    case ToolSource.ToolLocale:
      return "tools.sources.locale";
    default:
      return "tools.sources.selected";
  }
}

function Machines({
  t,
  detail,
  onOpenMachine,
}: {
  t: T;
  detail: ToolDetail;
  onOpenMachine: (name: string) => void;
}) {
  return (
    <>
      <p>{t("tools.detail.machinesHint")}</p>
      {detail.machines.length === 0 ? (
        <p>{t("tools.detail.machinesNone")}</p>
      ) : (
        <Table<ToolMachine>
          label={t("tools.detail.machines")}
          rows={detail.machines}
          getKey={(m) => m.machine}
          columns={[
            {
              key: "machine",
              header: t("tools.detail.machine"),
              cell: (m) => (
                <Button
                  variant="quiet"
                  icon={<MachinesIcon size="sm" />}
                  onClick={() => {
                    onOpenMachine(m.machine);
                  }}
                >
                  {m.machine}
                </Button>
              ),
            },
            {
              key: "version",
              header: t("tools.detail.version"),
              cell: (m) => m.version ?? "",
              mono: true,
            },
            {
              key: "why",
              header: t("tools.detail.why"),
              grow: true,
              cell: (m) => (
                <CellGroup>
                  {m.sources.map((s, i) => (
                    <Tag key={s} tone={i === 0 ? "accent" : "neutral"}>
                      {t(sourceKey(s))}
                    </Tag>
                  ))}
                </CellGroup>
              ),
            },
          ]}
        />
      )}
      {detail.unresolved.length > 0 && (
        <Callout
          tone="warning"
          title={t("tools.detail.unresolved", {
            machines: detail.unresolved.join(t("machines.overview.separator")),
          })}
        />
      )}
    </>
  );
}
