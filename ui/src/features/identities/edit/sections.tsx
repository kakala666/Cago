// The sections of an Identity's form, in page order: each a component and
// the fields it edits, which decide where a save's error shows.
import { Controller, useFormState } from "react-hook-form";
import {
  AddIcon,
  Button,
  DeleteIcon,
  FolderIcon,
  IconButton,
  Note,
  SwitchField,
  TextField,
} from "../../../kit";
import { useApi, type IdentitySettings } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { errorText, type EditorBinding, type EditorSection } from "../../config-editor";
import { Secrets } from "../Secrets";
import s from "../Identities.module.css";

/** What every section of an Identity's form is given. */
export type IdentityEditSectionProps = EditorBinding<IdentitySettings> & {
  /** The Identity's name. */
  identity: string;
};

function General({ control }: IdentityEditSectionProps) {
  const { t } = useTranslation();
  return (
    <Controller
      control={control}
      name="description"
      render={({ field, fieldState }) => (
        <TextField
          label={t("identities.edit.description")}
          description={t("identities.edit.descriptionHint")}
          value={field.value}
          onChange={field.onChange}
          onBlur={field.onBlur}
          error={errorText(fieldState.error)}
        />
      )}
    />
  );
}

function Git({ control }: IdentityEditSectionProps) {
  const { t } = useTranslation();
  return (
    <>
      <Controller
        control={control}
        name="git.userName"
        render={({ field, fieldState }) => (
          <TextField
            label={t("identities.git.userName")}
            description={t("identities.edit.userNameHint")}
            value={field.value}
            onChange={field.onChange}
            onBlur={field.onBlur}
            error={errorText(fieldState.error)}
          />
        )}
      />
      <Controller
        control={control}
        name="git.email"
        render={({ field, fieldState }) => (
          <TextField
            label={t("identities.git.email")}
            description={t("identities.edit.emailHint")}
            value={field.value}
            onChange={field.onChange}
            onBlur={field.onBlur}
            error={errorText(fieldState.error)}
          />
        )}
      />
    </>
  );
}

function Ssh({ control }: IdentityEditSectionProps) {
  const { t } = useTranslation();
  const api = useApi();
  const { errors } = useFormState({ control, name: "ssh" });
  const keyErrors = errors.ssh?.keys;
  return (
    <>
      <Controller
        control={control}
        name="ssh.keys"
        render={({ field }) => {
          const keys = field.value;
          const set = (i: number, v: string) => {
            field.onChange(keys.with(i, v));
          };
          return (
            <div className={s.stack}>
              <p>{t("identities.edit.keysHint")}</p>
              {keys.map((k, i) => {
                const n = i + 1;
                return (
                  <div key={i} className={s.key}>
                    <div className={s.grow}>
                      <TextField
                        label={t("identities.edit.key", { n })}
                        value={k}
                        onChange={(v) => {
                          set(i, v);
                        }}
                        error={errorText(keyErrors?.[i])}
                        mono
                      />
                    </div>
                    <IconButton
                      label={t("identities.edit.chooseKey", { n })}
                      icon={<FolderIcon size="sm" />}
                      onClick={() => {
                        void api.identities.chooseSshKey(k).then((path) => {
                          if (path !== "") set(i, path);
                        });
                      }}
                    />
                    <IconButton
                      label={t("identities.edit.removeKey", { n })}
                      icon={<DeleteIcon size="sm" />}
                      onClick={() => {
                        field.onChange(keys.toSpliced(i, 1));
                      }}
                    />
                  </div>
                );
              })}
              <div>
                <Button
                  icon={<AddIcon size="sm" />}
                  onClick={() => {
                    field.onChange([...keys, ""]);
                  }}
                >
                  {t("identities.edit.addKey")}
                </Button>
              </div>
            </div>
          );
        }}
      />
      <Controller
        control={control}
        name="ssh.hostAgent"
        render={({ field }) => (
          <SwitchField
            label={t("identities.edit.hostAgent")}
            description={t("identities.edit.hostAgentHint")}
            checked={field.value}
            onChange={field.onChange}
          />
        )}
      />
      {errors.ssh?.message !== undefined && <Note tone="error">{errors.ssh.message}</Note>}
    </>
  );
}

function SecretsSection({ control, identity, applyOwnChange }: IdentityEditSectionProps) {
  const { t } = useTranslation();
  return (
    <Controller
      control={control}
      name="secrets"
      render={({ field }) => (
        <div className={s.stack}>
          <p>{t("identities.edit.secretsHint")}</p>
          <Secrets
            identity={identity}
            names={field.value}
            run={(op) =>
              applyOwnChange(async () => {
                const change = await op();
                return { patch: { secrets: change.secrets }, version: change.version };
              })
            }
          />
        </div>
      )}
    />
  );
}

export const identityEditSections: readonly EditorSection<IdentityEditSectionProps>[] = [
  {
    id: "identity-edit-general",
    title: "identities.edit.sections.general",
    fields: ["description"],
    Component: General,
  },
  {
    id: "identity-edit-git",
    title: "identities.edit.sections.git",
    fields: ["git"],
    Component: Git,
  },
  {
    id: "identity-edit-ssh",
    title: "identities.edit.sections.ssh",
    fields: ["ssh"],
    Component: Ssh,
  },
  {
    id: "identity-edit-secrets",
    title: "identities.edit.sections.secrets",
    fields: ["secrets"],
    Component: SecretsSection,
  },
];
