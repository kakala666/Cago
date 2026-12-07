import { useState } from "react";
import { Dialog, TextField, useToast } from "../../kit";
import { ApiError, useApi, useCreateIdentity } from "../../lib/api";
import { useTranslation } from "../../lib/i18n";

export interface NewIdentityProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** The Identity was created. */
  onCreated: (name: string) => void;
}

type Field = "name" | "description" | "git.userName" | "git.email";

/**
 * Creates an Identity in one step from its name, description and git user;
 * the rest is set by editing it afterwards.
 */
export function NewIdentity({ open, onOpenChange, onCreated }: NewIdentityProps) {
  const { t } = useTranslation();
  const api = useApi();
  const toast = useToast();
  const create = useCreateIdentity();
  const [values, setValues] = useState<Record<Field, string>>(empty);
  const [errors, setErrors] = useState<Partial<Record<Field, string>>>({});
  const [error, setError] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState(false);

  function reset(next: boolean) {
    if (!next) {
      setValues(empty);
      setErrors({});
      setError(undefined);
    }
    onOpenChange(next);
  }

  async function submit() {
    setBusy(true);
    setErrors({});
    setError(undefined);
    try {
      // The whole configuration, as the form fills it in: cagod creates it
      // in one step, or nothing.
      const skeleton = `apiVersion: cago/v1\nkind: Identity\nname: ${JSON.stringify(values.name.trim())}\n`;
      const yaml = await api.identities.settingsToYaml(skeleton, {
        description: values.description.trim(),
        git: { userName: values["git.userName"].trim(), email: values["git.email"].trim() },
        ssh: { keys: [], hostAgent: false },
        secrets: [],
      });
      const created = await create.mutateAsync(yaml);
      toast({ title: t("identities.new.created", { name: created.name }) });
      reset(false);
      onCreated(created.name);
    } catch (err) {
      const e = err instanceof ApiError ? err : new ApiError("internal", String(err));
      if (e.field !== undefined && e.field in values) setErrors({ [e.field]: e.message });
      else setError(e.message);
    } finally {
      setBusy(false);
    }
  }

  const field = (name: Field, label: string, description?: string) => (
    <TextField
      label={label}
      description={description}
      value={values[name]}
      onChange={(v) => {
        setValues((old) => ({ ...old, [name]: v }));
        // The user may have put it right; the next try says again if not.
        setErrors((old) => ({ ...old, [name]: undefined }));
      }}
      error={errors[name]}
      mono={name === "name"}
    />
  );

  return (
    <Dialog
      open={open}
      onOpenChange={reset}
      title={t("identities.new.title")}
      description={t("identities.new.hint")}
      submitLabel={t("identities.new.create")}
      cancelLabel={t("identities.cancel")}
      busy={busy}
      error={error}
      onSubmit={() => void submit()}
    >
      {field("name", t("identities.new.name"), t("identities.new.nameHint"))}
      {field("description", t("identities.edit.description"), t("identities.edit.descriptionHint"))}
      {field("git.userName", t("identities.git.userName"))}
      {field("git.email", t("identities.git.email"))}
    </Dialog>
  );
}

const empty: Record<Field, string> = {
  name: "",
  description: "",
  "git.userName": "",
  "git.email": "",
};
