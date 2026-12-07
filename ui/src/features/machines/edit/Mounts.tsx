import { Controller, useFieldArray, useWatch, type Control } from "react-hook-form";
import {
  AddIcon,
  Button,
  FieldGroup,
  FieldHint,
  IconButton,
  RemoveIcon,
  SwitchField,
  TextField,
} from "../../../kit";
import { useApi, type MachineSettings } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { errorText } from "./fieldText";
import s from "./Edit.module.css";
import type { EditSectionProps, MachineEditSection } from "./types";

function Mounts({ control }: EditSectionProps) {
  const { t } = useTranslation();
  const { fields, append, remove } = useFieldArray({ control, name: "mounts" });
  return (
    <div className={s.body}>
      <FieldHint>{t("machines.edit.mountsHint")}</FieldHint>
      {fields.map((f, i) => (
        <FieldGroup key={f.id} divided label={t("machines.edit.mountN", { n: i + 1 })}>
          <div className={s.row}>
            <HostFolder control={control} index={i} />
            <Controller
              control={control}
              name={`mounts.${i}.target`}
              render={({ field, fieldState }) => (
                <TextField
                  label={t("machines.edit.mountTarget")}
                  placeholder="/work/app"
                  mono
                  value={field.value}
                  onChange={field.onChange}
                  onBlur={field.onBlur}
                  error={errorText(fieldState.error)}
                />
              )}
            />
          </div>
          <div className={s.switches}>
            <Controller
              control={control}
              name={`mounts.${i}.writable`}
              render={({ field, fieldState }) => (
                <SwitchField
                  label={t("machines.edit.mountWritable")}
                  checked={field.value}
                  onChange={field.onChange}
                  error={errorText(fieldState.error)}
                />
              )}
            />
            <Controller
              control={control}
              name={`mounts.${i}.sync`}
              render={({ field, fieldState }) => (
                <SwitchField
                  label={t("machines.edit.mountSync")}
                  checked={field.value}
                  onChange={field.onChange}
                  error={errorText(fieldState.error)}
                />
              )}
            />
            <IconButton
              label={t("machines.edit.removeMount")}
              icon={<RemoveIcon size="sm" />}
              onClick={() => {
                remove(i);
              }}
            />
          </div>
        </FieldGroup>
      ))}
      <FieldHint>{t("machines.edit.mountSyncHint")}</FieldHint>
      <div>
        <Button
          icon={<AddIcon size="sm" />}
          onClick={() => {
            append({ host: "", target: "", writable: false, sync: false });
          }}
        >
          {t("machines.edit.addMount")}
        </Button>
      </div>
    </div>
  );
}

/** A Mount's host folder: typed, or chosen with the system's dialog. */
function HostFolder({ control, index }: { control: Control<MachineSettings>; index: number }) {
  const { t } = useTranslation();
  const api = useApi();
  const current = useWatch({ control, name: `mounts.${index}.host` });
  return (
    <Controller
      control={control}
      name={`mounts.${index}.host`}
      render={({ field, fieldState }) => (
        <TextField
          label={t("machines.edit.mountHost")}
          mono
          value={field.value}
          onChange={field.onChange}
          onBlur={field.onBlur}
          error={errorText(fieldState.error)}
          action={
            <Button
              onClick={() => {
                void api.machines.chooseMountFolder(current).then((dir) => {
                  if (dir !== "") field.onChange(dir);
                });
              }}
            >
              {t("machines.edit.browse")}
            </Button>
          }
        />
      )}
    />
  );
}

export const mounts: MachineEditSection = {
  id: "edit-mounts",
  title: "machines.edit.sections.mounts",
  fields: ["mounts"],
  Component: Mounts,
};
