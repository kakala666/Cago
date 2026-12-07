import { Controller } from "react-hook-form";
import { SwitchField, TextField } from "../../../kit";
import { useTranslation } from "../../../lib/i18n";
import { errorText } from "./fieldText";
import type { EditSectionProps, MachineEditSection } from "./types";

function Lifecycle({ control }: EditSectionProps) {
  const { t } = useTranslation();
  return (
    <>
      <Controller
        control={control}
        name="autoStart"
        render={({ field, fieldState }) => (
          <SwitchField
            label={t("machines.edit.autoStart")}
            description={t("machines.edit.autoStartHint")}
            checked={field.value}
            onChange={field.onChange}
            error={errorText(fieldState.error)}
          />
        )}
      />
      <Controller
        control={control}
        name="idleStop"
        render={({ field, fieldState }) => (
          <TextField
            label={t("machines.edit.idleStop")}
            description={t("machines.edit.idleStopHint")}
            mono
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

export const lifecycle: MachineEditSection = {
  id: "edit-lifecycle",
  title: "machines.edit.sections.lifecycle",
  fields: ["autoStart", "idleStop"],
  Component: Lifecycle,
};
