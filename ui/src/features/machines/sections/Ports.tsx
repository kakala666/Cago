import {
  CellGroup,
  CellStack,
  Code,
  CopyIcon,
  IconButton,
  Note,
  OpenExternalIcon,
  Table,
  Tag,
} from "../../../kit";
import { useApi, type PortForward } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import type { MachineSection, SectionProps } from "./types";

function Ports({ detail }: SectionProps) {
  const { t } = useTranslation();
  if (detail.ports.length === 0) return <p>{t("machines.portForwards.none")}</p>;
  return (
    <Table
      label={t("machines.sections.ports")}
      rows={detail.ports}
      getKey={(p) => `${p.protocol}/${String(p.guestPort)}`}
      columns={[
        {
          key: "guest",
          header: t("machines.portForwards.guest"),
          mono: true,
          cell: (p) => (
            <CellGroup>
              {p.guestPort}
              {p.protocol !== "tcp" && <Tag>{p.protocol.toUpperCase()}</Tag>}
            </CellGroup>
          ),
        },
        {
          key: "host",
          header: t("machines.portForwards.host"),
          grow: true,
          cell: (p) => <HostCell port={p} />,
        },
      ]}
    />
  );
}

/** Where the Port Forward listens on the host, and what to know about it. */
function HostCell({ port: p }: { port: PortForward }) {
  const { t } = useTranslation();
  const api = useApi();
  const tags = (
    <>
      {p.movedFrom !== undefined && <Tag tone="warning">{t("machines.portForwards.moved")}</Tag>}
      {p.rule && <Tag>{t("machines.portForwards.rule")}</Tag>}
      {p.lan && <Tag tone="accent">{t("machines.portForwards.lan")}</Tag>}
    </>
  );
  if (p.failure) {
    return (
      <CellStack>
        <Note tone="error" title={t("machines.portForwards.failed")}>
          {p.failure}
        </Note>
        <CellGroup>{tags}</CellGroup>
      </CellStack>
    );
  }
  if (!p.host) {
    return (
      <CellGroup>
        {t("machines.portForwards.notListening")}
        {tags}
      </CellGroup>
    );
  }
  const address = p.host;
  const url = p.protocol === "tcp" ? browserURL(address) : undefined;
  return (
    <CellStack>
      <CellGroup>
        <Code>{address}</Code>
        <IconButton
          label={t("machines.portForwards.copy", { address })}
          icon={<CopyIcon size="sm" />}
          onClick={() => void api.system.copyText(address)}
        />
        {url && (
          <IconButton
            label={t("machines.portForwards.open", { address })}
            icon={<OpenExternalIcon size="sm" />}
            onClick={() => void api.system.openURL(url)}
          />
        )}
        {tags}
      </CellGroup>
      {p.movedFrom !== undefined && (
        <span>
          {t("machines.portForwards.movedWhy", { wanted: p.movedFrom, port: portOf(address) })}
        </span>
      )}
    </CellStack>
  );
}

/** The address in a browser on this host: one listening on every interface is on loopback too. */
export function browserURL(address: string): string {
  const local = address.replace(/^0\.0\.0\.0:/, "127.0.0.1:").replace(/^\[::\]:/, "[::1]:");
  return `http://${local}`;
}

function portOf(address: string): string {
  return address.slice(address.lastIndexOf(":") + 1);
}

export const ports: MachineSection = {
  id: "ports",
  title: "machines.sections.ports",
  Component: Ports,
};
