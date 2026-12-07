import { Controller, type Control } from "react-hook-form";
import { SelectField, TextField } from "../../../kit";
import type { IdentityRow, MachineSettings } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { errorText } from "./fieldText";
import type { EditSectionProps, MachineEditSection } from "./types";

function General({ control, identities }: EditSectionProps) {
  return (
    <>
      <DisplayNameField control={control} />
      <IdentityField control={control} identities={identities} />
    </>
  );
}

/** The display name; the new-machine wizard asks for it with the name. */
export function DisplayNameField({ control }: { control: Control<MachineSettings> }) {
  const { t } = useTranslation();
  return (
    <Controller
      control={control}
      name="displayName"
      render={({ field, fieldState }) => (
        <TextField
          label={t("machines.edit.displayName")}
          description={t("machines.edit.displayNameHint")}
          value={field.value}
          onChange={field.onChange}
          onBlur={field.onBlur}
          error={errorText(fieldState.error)}
        />
      )}
    />
  );
}

/** The Identity bound, chosen from identities. */
export function IdentityField({
  control,
  identities,
}: {
  control: Control<MachineSettings>;
  identities: IdentityRow[];
}) {
  const { t } = useTranslation();
  return (
    <Controller
      control={control}
      name="identity"
      render={({ field, fieldState }) => {
        const names = identities.map((i) => i.name);
        // One no longer listed stays choosable, so the form shows what is set.
        if (field.value !== "" && !names.includes(field.value)) names.push(field.value);
        return (
          <SelectField
            label={t("machines.edit.identity")}
            description={t("machines.edit.identityHint")}
            options={[
              { value: "", label: t("machines.edit.identityNone") },
              ...names.map((n) => ({ value: n, label: n })),
            ]}
            value={field.value}
            onChange={field.onChange}
            error={errorText(fieldState.error)}
          />
        );
      }}
    />
  );
}

export const general: MachineEditSection = {
  id: "edit-general",
  title: "machines.edit.sections.general",
  fields: ["displayName", "identity"],
  Component: General,
};
