import { Controller, useWatch } from "react-hook-form";
import { FieldHint, TextField } from "../../../kit";
import { useLocaleChoices, useToolPlan, type MachineSettings } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { errorText } from "./fieldText";
import s from "./Edit.module.css";
import type { EditSectionProps, MachineEditSection } from "./types";

function Locale({ control }: EditSectionProps) {
  const { t } = useTranslation();
  const choices = useLocaleChoices().data;
  const values = useWatch({ control }) as MachineSettings;
  const localeTools = useToolPlan(values).data?.localeTools ?? [];
  const host = (value: string | undefined) =>
    t("machines.edit.followHost", { value: value || t("machines.edit.imageDefault") });
  return (
    <div className={s.body}>
      <div className={s.row}>
        <Controller
          control={control}
          name="locale.language"
          render={({ field, fieldState }) => (
            <TextField
              label={t("machines.edit.language")}
              description={t("machines.edit.languageHint")}
              placeholder={choices && host(choices.hostLanguage)}
              mono
              suggestions={choices?.languages}
              value={field.value}
              onChange={(v) => {
                field.onChange(v.trim());
              }}
              onBlur={field.onBlur}
              error={errorText(fieldState.error)}
            />
          )}
        />
        <Controller
          control={control}
          name="locale.timezone"
          render={({ field, fieldState }) => (
            <TextField
              label={t("machines.edit.timezone")}
              description={t("machines.edit.timezoneHint")}
              placeholder={choices && host(choices.hostTimezone)}
              mono
              suggestions={choices?.timezones.map((z) => ({ value: z, label: z }))}
              value={field.value}
              onChange={(v) => {
                field.onChange(v.trim());
              }}
              onBlur={field.onBlur}
              error={errorText(fieldState.error)}
            />
          )}
        />
      </div>
      {localeTools.length > 0 && (
        <FieldHint role="status">
          {t("machines.edit.localeFonts", { tools: localeTools.join(", ") })}
        </FieldHint>
      )}
    </div>
  );
}

export const locale: MachineEditSection = {
  id: "edit-locale",
  title: "machines.edit.sections.locale",
  fields: ["locale"],
  Component: Locale,
};
