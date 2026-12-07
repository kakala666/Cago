import { Controller, useFieldArray } from "react-hook-form";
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
import { useTranslation } from "../../../lib/i18n";
import { errorText } from "./fieldText";
import s from "./Edit.module.css";
import type { EditSectionProps, MachineEditSection } from "./types";

/** A port as typed: NaN while empty or not a number, which the Go side refuses. */
function port(v: string): number {
  return v.trim() === "" ? Number.NaN : Number(v);
}

function PortForwards({ control }: EditSectionProps) {
  const { t } = useTranslation();
  const { fields, append, remove } = useFieldArray({ control, name: "portForwards" });
  return (
    <div className={s.body}>
      <FieldHint>{t("machines.edit.portForwardsHint")}</FieldHint>
      {fields.map((f, i) => (
        <FieldGroup key={f.id} divided label={t("machines.edit.portForwardN", { n: i + 1 })}>
          <div className={s.row}>
            <Controller
              control={control}
              name={`portForwards.${i}.guest`}
              render={({ field, fieldState }) => (
                <TextField
                  label={t("machines.edit.guestPort")}
                  inputMode="numeric"
                  mono
                  value={Number.isNaN(field.value) ? "" : String(field.value)}
                  onChange={(v) => {
                    field.onChange(port(v));
                  }}
                  onBlur={field.onBlur}
                  error={errorText(fieldState.error)}
                />
              )}
            />
            <Controller
              control={control}
              name={`portForwards.${i}.host`}
              render={({ field, fieldState }) => (
                <TextField
                  label={t("machines.edit.hostPort")}
                  placeholder={t("machines.edit.hostPortSame")}
                  inputMode="numeric"
                  mono
                  value={field.value === 0 || Number.isNaN(field.value) ? "" : String(field.value)}
                  onChange={(v) => {
                    // Empty: the same port as in the machine.
                    field.onChange(v.trim() === "" ? 0 : port(v));
                  }}
                  onBlur={field.onBlur}
                  error={errorText(fieldState.error)}
                />
              )}
            />
          </div>
          <div className={s.switches}>
            <Controller
              control={control}
              name={`portForwards.${i}.lan`}
              render={({ field, fieldState }) => (
                <SwitchField
                  label={t("machines.edit.lan")}
                  description={t("machines.edit.lanHint")}
                  checked={field.value}
                  onChange={field.onChange}
                  error={errorText(fieldState.error)}
                />
              )}
            />
            <IconButton
              label={t("machines.edit.removePortForward")}
              icon={<RemoveIcon size="sm" />}
              onClick={() => {
                remove(i);
              }}
            />
          </div>
        </FieldGroup>
      ))}
      <div>
        <Button
          icon={<AddIcon size="sm" />}
          onClick={() => {
            append({ guest: Number.NaN, host: 0, lan: false });
          }}
        >
          {t("machines.edit.addPortForward")}
        </Button>
      </div>
    </div>
  );
}

export const portForwards: MachineEditSection = {
  id: "edit-port-forwards",
  title: "machines.edit.sections.portForwards",
  fields: ["portForwards"],
  Component: PortForwards,
};
