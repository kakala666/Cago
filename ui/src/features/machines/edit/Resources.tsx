import { Controller } from "react-hook-form";
import { TextField } from "../../../kit";
import { useTranslation } from "../../../lib/i18n";
import { errorText } from "./fieldText";
import s from "./Edit.module.css";
import type { EditSectionProps, MachineEditSection } from "./types";

function Resources({ control }: EditSectionProps) {
  const { t } = useTranslation();
  return (
    <div className={s.row}>
      <Controller
        control={control}
        name="resources.cpus"
        render={({ field, fieldState }) => (
          <TextField
            label={t("machines.edit.cpus")}
            inputMode="numeric"
            mono
            value={Number.isNaN(field.value) ? "" : String(field.value)}
            onChange={(v) => {
              field.onChange(v.trim() === "" ? Number.NaN : Number(v));
            }}
            onBlur={field.onBlur}
            error={errorText(fieldState.error)}
          />
        )}
      />
      <Controller
        control={control}
        name="resources.memory"
        render={({ field, fieldState }) => (
          <TextField
            label={t("machines.edit.memory")}
            description={t("machines.edit.memoryHint")}
            mono
            value={field.value}
            onChange={field.onChange}
            onBlur={field.onBlur}
            error={errorText(fieldState.error)}
          />
        )}
      />
      <Controller
        control={control}
        name="resources.disk"
        render={({ field, fieldState }) => (
          <TextField
            label={t("machines.edit.disk")}
            description={t("machines.edit.diskHint")}
            mono
            value={field.value}
            onChange={field.onChange}
            onBlur={field.onBlur}
            error={errorText(fieldState.error)}
          />
        )}
      />
    </div>
  );
}

export const resources: MachineEditSection = {
  id: "edit-resources",
  title: "machines.edit.sections.resources",
  fields: ["resources"],
  Component: Resources,
};
