import { useState } from "react";
import {
  Button,
  ConfirmDialog,
  DeleteIcon,
  Dialog,
  EditIcon,
  IconButton,
  AddIcon,
  Table,
  Tag,
  TextField,
  useToast,
  CellGroup,
} from "../../kit";
import { useIdentitySecret, useIdentitySecretStatus, type SecretChange } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";
import { secretShown, type SecretShown } from "../../lib/secretState";
import s from "./Identities.module.css";

export interface SecretsProps {
  identity: string;
  /** The Secrets' names; their values are never read back. */
  names: string[];
  disabled?: boolean;
  /**
   * Runs a change of the Secrets, which cagod saves at once; the editor
   * passes its own, to take in the new version. Rejects as op does.
   */
  run?: (op: () => Promise<SecretChange>) => Promise<void>;
}

type Editing = { kind: "add" } | { kind: "replace"; name: string };

const runAlone = async (op: () => Promise<SecretChange>) => {
  await op();
};

/** Whether a Secret has a value; nothing while that is being read. */
function SecretTag({ shown }: { shown: SecretShown | undefined }) {
  const { t } = useTranslation();
  if (shown === undefined) return null;
  return <Tag tone={shown === "unset" ? "warning" : "neutral"}>{t(`secretStatus.${shown}`)}</Tag>;
}

/**
 * An Identity's Secrets by name, with adding one, replacing a value and
 * deleting one. A value is only typed: once saved, it is not shown again.
 */
export function Secrets({ identity, names, disabled = false, run = runAlone }: SecretsProps) {
  const { t } = useTranslation();
  const toast = useToast();
  const secret = useIdentitySecret(identity);
  const status = useIdentitySecretStatus(identity);
  const [editing, setEditing] = useState<Editing | null>(null);
  const [name, setName] = useState("");
  const [value, setValue] = useState("");
  const [deleting, setDeleting] = useState<string | null>(null);
  const [error, setError] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState(false);

  function open(next: Editing | null) {
    setEditing(next);
    setName("");
    setValue("");
    setError(undefined);
  }

  async function change(secretName: string, newValue: string | undefined, done: string) {
    setBusy(true);
    setError(undefined);
    try {
      await run(() => secret.mutateAsync({ name: secretName, value: newValue }));
      open(null);
      setDeleting(null);
      toast({ title: done });
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  }

  const replacing = editing?.kind === "replace" ? editing.name : undefined;

  return (
    <div className={s.stack}>
      {names.length === 0 ? (
        <p>{t("identities.secrets.none")}</p>
      ) : (
        <Table
          label={t("identities.sections.secrets")}
          rows={names}
          getKey={(n) => n}
          columns={[
            {
              key: "name",
              header: t("identities.secrets.name"),
              mono: true,
              grow: true,
              cell: (n) => n,
            },
            {
              key: "status",
              header: t("secretStatus.label"),
              cell: (n) => <SecretTag shown={secretShown(status, n)} />,
            },
            {
              key: "actions",
              header: "",
              cell: (n) => (
                <CellGroup>
                  <IconButton
                    label={t("identities.secrets.replaceLabel", { name: n })}
                    icon={<EditIcon size="sm" />}
                    disabled={disabled}
                    onClick={() => {
                      open({ kind: "replace", name: n });
                    }}
                  />
                  <IconButton
                    label={t("identities.secrets.deleteLabel", { name: n })}
                    icon={<DeleteIcon size="sm" />}
                    disabled={disabled}
                    onClick={() => {
                      setError(undefined);
                      setDeleting(n);
                    }}
                  />
                </CellGroup>
              ),
            },
          ]}
        />
      )}
      {names.length > 0 && status.data?.known === false && <p>{t("secretStatus.unknownHint")}</p>}
      {names.length > 0 && status.isError && <p>{status.error.message}</p>}
      <div>
        <Button
          icon={<AddIcon size="sm" />}
          disabled={disabled}
          onClick={() => {
            open({ kind: "add" });
          }}
        >
          {t("identities.secrets.add")}
        </Button>
      </div>
      <Dialog
        open={editing !== null}
        onOpenChange={(o) => {
          if (!o) open(null);
        }}
        title={
          replacing === undefined
            ? t("identities.secrets.addTitle")
            : t("identities.secrets.replaceTitle", { name: replacing })
        }
        submitLabel={t("identities.secrets.save")}
        cancelLabel={t("identities.cancel")}
        busy={busy}
        error={error}
        onSubmit={() => {
          const n = replacing ?? name.trim();
          void change(n, value, t("identities.secrets.saved", { name: n }));
        }}
      >
        {replacing === undefined && (
          <TextField
            label={t("identities.secrets.name")}
            description={t("identities.secrets.nameHint")}
            value={name}
            onChange={setName}
            mono
          />
        )}
        <TextField
          label={t("identities.secrets.value")}
          description={t("identities.secrets.valueHint")}
          value={value}
          onChange={setValue}
          secret
        />
      </Dialog>
      <ConfirmDialog
        open={deleting !== null}
        onOpenChange={(o) => {
          if (!o) setDeleting(null);
        }}
        title={t("identities.secrets.deleteTitle", { name: deleting ?? "" })}
        confirmLabel={t("identities.secrets.delete")}
        cancelLabel={t("identities.cancel")}
        busy={busy}
        error={error}
        onConfirm={() => {
          if (deleting === null) return;
          void change(deleting, undefined, t("identities.secrets.deleted", { name: deleting }));
        }}
      >
        <p>{t("identities.secrets.deleteText")}</p>
      </ConfirmDialog>
    </div>
  );
}
