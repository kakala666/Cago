import { useState, type ReactNode } from "react";
import {
  Button,
  Callout,
  Code,
  CodeBlock,
  ConfirmDialog,
  DeleteIcon,
  DetailPage,
  DetailSection,
  EditIcon,
  EmptyState,
  Facts,
  MachinesIcon,
  Table,
  Tag,
  CellGroup,
  useToast,
} from "../../kit";
import {
  useDeleteIdentity,
  useIdentityDetail,
  useWritesBlocked,
  type IdentityDetail,
  type IdentityRow,
  type Script,
} from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { IdentityEditor } from "./edit/IdentityEditor";
import { Secrets } from "./Secrets";
import s from "./Identities.module.css";

export interface IdentityPageProps {
  name: string | undefined;
  identities: IdentityRow[] | undefined;
  /** The Identity was deleted. */
  onDeleted: () => void;
  onOpenMachine: (name: string) => void;
}

/** The selected Identity as one page: its header, then its sections. */
export function IdentityPage({ name, identities, onDeleted, onOpenMachine }: IdentityPageProps) {
  const { t } = useTranslation();
  if (name === undefined) return <EmptyState title={t("identities.selectHint")} />;
  if (identities === undefined) return null;
  const row = identities.find((i) => i.name === name);
  if (!row) return <EmptyState title={t("identities.notFound", { name })} />;
  return <Page key={row.name} row={row} onDeleted={onDeleted} onOpenMachine={onOpenMachine} />;
}

function Page({
  row,
  onDeleted,
  onOpenMachine,
}: {
  row: IdentityRow;
  onDeleted: () => void;
  onOpenMachine: (name: string) => void;
}) {
  const { t } = useTranslation();
  const toast = useToast();
  const detail = useIdentityDetail(row.name);
  const writesBlocked = useWritesBlocked();
  const remove = useDeleteIdentity();
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  // Delete was asked for while Machines use it: why it cannot be.
  const [inUse, setInUse] = useState(false);

  function askDelete(d: IdentityDetail) {
    if (d.machines.length > 0) {
      setInUse(true);
      return;
    }
    remove.reset();
    setConfirmDelete(true);
  }

  let body;
  let index;
  if (detail.isSuccess && editing) {
    body = (
      <IdentityEditor
        identity={row.name}
        onDone={() => {
          setEditing(false);
        }}
      />
    );
  } else if (detail.isError) {
    body = (
      <Callout tone="error" title={t("identities.detail.loadFailed")}>
        {detail.error.message}
      </Callout>
    );
  } else if (detail.isSuccess) {
    const shown = sections(t, detail.data, writesBlocked, onOpenMachine);
    index = shown.map((sec) => ({ id: sec.id, label: sec.title }));
    body = (
      <>
        {inUse && (
          <InUse
            detail={detail.data}
            onOpenMachine={onOpenMachine}
            onDismiss={() => {
              setInUse(false);
            }}
          />
        )}
        {shown.map((sec) => (
          <DetailSection key={sec.id} id={sec.id} title={sec.title}>
            {sec.content}
          </DetailSection>
        ))}
      </>
    );
  }

  return (
    <DetailPage
      title={row.name}
      subtitle={row.description === "" ? undefined : row.description}
      actions={
        !editing && (
          <>
            <Button
              icon={<EditIcon size="sm" />}
              disabled={!detail.isSuccess || writesBlocked}
              onClick={() => {
                setInUse(false);
                setEditing(true);
              }}
            >
              {t("identities.edit.edit")}
            </Button>
            <Button
              icon={<DeleteIcon size="sm" />}
              disabled={!detail.isSuccess || writesBlocked}
              onClick={() => {
                if (detail.data) askDelete(detail.data);
              }}
            >
              {t("identities.delete.delete")}
            </Button>
          </>
        )
      }
      index={index}
      indexLabel={t("identities.detail.indexLabel")}
    >
      {body}
      <ConfirmDialog
        open={confirmDelete}
        onOpenChange={(o) => {
          if (!o) setConfirmDelete(false);
        }}
        title={t("identities.delete.title", { name: row.name })}
        confirmLabel={t("identities.delete.delete")}
        cancelLabel={t("identities.cancel")}
        busy={remove.isPending}
        error={remove.error?.message}
        onConfirm={() => {
          remove.mutate(row.name, {
            onSuccess: () => {
              setConfirmDelete(false);
              toast({ title: t("identities.delete.deleted", { name: row.name }) });
              onDeleted();
            },
          });
        }}
      >
        <p>{t("identities.delete.text")}</p>
      </ConfirmDialog>
    </DetailPage>
  );
}

/** Why the Identity cannot be deleted: the Machines using it, to go to. */
function InUse({
  detail,
  onOpenMachine,
  onDismiss,
}: {
  detail: IdentityDetail;
  onOpenMachine: (name: string) => void;
  onDismiss: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Callout
      tone="warning"
      title={t("identities.delete.inUseTitle", { name: detail.name })}
      action={<Button onClick={onDismiss}>{t("identities.delete.dismiss")}</Button>}
    >
      <div className={s.stack}>
        <p>{t("identities.delete.inUseText")}</p>
        <MachineLinks names={detail.machines} onOpen={onOpenMachine} />
      </div>
    </Callout>
  );
}

function MachineLinks({ names, onOpen }: { names: string[]; onOpen: (name: string) => void }) {
  const { t } = useTranslation();
  return (
    <div className={s.wrap}>
      {names.map((m) => (
        <Button
          key={m}
          variant="quiet"
          icon={<MachinesIcon size="sm" />}
          onClick={() => {
            onOpen(m);
          }}
        >
          {t("identities.machines.open", { name: m })}
        </Button>
      ))}
    </div>
  );
}

interface Section {
  id: string;
  title: string;
  content: ReactNode;
}

/** The sections of an Identity's page, in order. */
function sections(
  t: ReturnType<typeof useTranslation>["t"],
  d: IdentityDetail,
  writesBlocked: boolean,
  onOpenMachine: (name: string) => void,
): Section[] {
  return [
    { id: "identity-git", title: t("identities.sections.git"), content: <Git detail={d} /> },
    { id: "identity-ssh", title: t("identities.sections.ssh"), content: <Ssh detail={d} /> },
    { id: "identity-env", title: t("identities.sections.env"), content: <Env detail={d} /> },
    {
      id: "identity-secrets",
      title: t("identities.sections.secrets"),
      content: <Secrets identity={d.name} names={d.secrets} disabled={writesBlocked} />,
    },
    {
      id: "identity-mounts",
      title: t("identities.sections.mounts"),
      content: <Mounts detail={d} />,
    },
    {
      id: "identity-scripts",
      title: t("identities.sections.scripts"),
      content: <Scripts detail={d} />,
    },
    {
      id: "identity-machines",
      title: t("identities.sections.machines"),
      content: <Machines detail={d} onOpen={onOpenMachine} />,
    },
  ];
}

function Git({ detail: d }: { detail: IdentityDetail }) {
  const { t } = useTranslation();
  const or = (v: string) => (v === "" ? t("identities.notSet") : v);
  return (
    <Facts
      items={[
        { label: t("identities.git.userName"), value: or(d.git.userName) },
        { label: t("identities.git.email"), value: or(d.git.email) },
      ]}
    />
  );
}

function Ssh({ detail: d }: { detail: IdentityDetail }) {
  const { t } = useTranslation();
  return (
    <Facts
      items={[
        {
          label: t("identities.ssh.keys"),
          value:
            d.ssh.keys.length === 0 ? (
              t("identities.ssh.noKeys")
            ) : (
              <span className={s.stack}>
                {d.ssh.keys.map((k) => (
                  <Code key={k}>{k}</Code>
                ))}
              </span>
            ),
        },
        {
          label: t("identities.ssh.hostAgent"),
          value: d.ssh.hostAgent ? t("identities.ssh.forwarded") : t("identities.ssh.notForwarded"),
        },
      ]}
    />
  );
}

function Env({ detail: d }: { detail: IdentityDetail }) {
  const { t } = useTranslation();
  if (d.env.length === 0) return <p>{t("identities.env.none")}</p>;
  return (
    <Table
      label={t("identities.sections.env")}
      rows={d.env}
      getKey={(e) => e.name}
      columns={[
        { key: "name", header: t("identities.env.name"), mono: true, cell: (e) => e.name },
        {
          key: "value",
          header: t("identities.env.value"),
          mono: true,
          grow: true,
          cell: (e) => e.value,
        },
      ]}
    />
  );
}

function Mounts({ detail: d }: { detail: IdentityDetail }) {
  const { t } = useTranslation();
  if (d.mounts.length === 0) return <p>{t("identities.mounts.none")}</p>;
  return (
    <Table
      label={t("identities.sections.mounts")}
      rows={d.mounts}
      getKey={(m) => m.target}
      columns={[
        { key: "host", header: t("identities.mounts.host"), mono: true, cell: (m) => m.host },
        {
          key: "target",
          header: t("identities.mounts.target"),
          mono: true,
          cell: (m) => m.target,
        },
        {
          key: "how",
          header: t("identities.mounts.how"),
          grow: true,
          cell: (m) => (
            <CellGroup>
              <Tag>{m.sync ? t("identities.mounts.synced") : t("identities.mounts.shared")}</Tag>
              <Tag>
                {m.writable ? t("identities.mounts.writable") : t("identities.mounts.readOnly")}
              </Tag>
            </CellGroup>
          ),
        },
      ]}
    />
  );
}

function Scripts({ detail: d }: { detail: IdentityDetail }) {
  const { t } = useTranslation();
  if (d.provisionScripts.length === 0 && d.startupScripts.length === 0) {
    return <p>{t("identities.scripts.none")}</p>;
  }
  const list = (title: string, scripts: Script[]) =>
    scripts.length > 0 && (
      <div className={s.stack}>
        <p>{title}</p>
        {scripts.map((sc, i) => (
          <div key={i} className={s.stack}>
            {sc.asRoot && (
              <div>
                <Tag tone="warning">{t("identities.scripts.asRoot")}</Tag>
              </div>
            )}
            <CodeBlock label={title}>{sc.content}</CodeBlock>
          </div>
        ))}
      </div>
    );
  return (
    <div className={s.stack}>
      {list(t("identities.scripts.provision"), d.provisionScripts)}
      {list(t("identities.scripts.startup"), d.startupScripts)}
    </div>
  );
}

function Machines({
  detail: d,
  onOpen,
}: {
  detail: IdentityDetail;
  onOpen: (name: string) => void;
}) {
  const { t } = useTranslation();
  if (d.machines.length === 0) return <p>{t("identities.machines.none")}</p>;
  return <MachineLinks names={d.machines} onOpen={onOpen} />;
}
