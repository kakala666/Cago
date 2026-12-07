import { Table, Tag } from "../../../kit";
import { useTranslation } from "../../../lib/i18n";
import { secretShown } from "../../../lib/secretState";
import s from "./Edit.module.css";
import type { EditSectionProps, MachineEditSection } from "./types";

/**
 * The Machine's own Secrets, by name, and whether each has a value. Values
 * are set with the CLI, and never shown.
 */
function Secrets({ secretStatus }: EditSectionProps) {
  const { t } = useTranslation();
  if (secretStatus === undefined) return null;
  const st = secretStatus.data;
  if (st === undefined) {
    return secretStatus.isError ? <p>{secretStatus.error.message}</p> : null;
  }
  if (!st.known) return <p>{t("secretStatus.unknownHint")}</p>;
  if (st.secrets.length === 0) return <p>{t("machines.edit.secretsNone")}</p>;
  return (
    <div className={s.body}>
      <Table
        label={t("machines.edit.sections.secrets")}
        rows={st.secrets.map((x) => x.name)}
        getKey={(n) => n}
        columns={[
          {
            key: "name",
            header: t("machines.edit.secretName"),
            mono: true,
            grow: true,
            cell: (n) => n,
          },
          {
            key: "status",
            header: t("secretStatus.label"),
            cell: (n) => {
              const shown = secretShown(secretStatus, n) ?? "unknown";
              return (
                <Tag tone={shown === "unset" ? "warning" : "neutral"}>
                  {t(`secretStatus.${shown}`)}
                </Tag>
              );
            },
          },
        ]}
      />
      <p>{t("machines.edit.secretsHint")}</p>
    </div>
  );
}

export const secrets: MachineEditSection = {
  id: "edit-secrets",
  title: "machines.edit.sections.secrets",
  fields: [],
  Component: Secrets,
};
