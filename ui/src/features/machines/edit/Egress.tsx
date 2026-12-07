import { useController } from "react-hook-form";
import { SelectField, TextField } from "../../../kit";
import { EgressMode } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { errorText } from "./fieldText";
import { hasUser } from "./proxy";
import s from "./Edit.module.css";
import type { EditSectionProps, MachineEditSection } from "./types";

const modes = [EgressMode.EgressDirect, EgressMode.EgressProxy, EgressMode.EgressOffline] as const;
const proxyMode: string = EgressMode.EgressProxy;

function Egress({ control, proxyPassword, onProxyPasswordChange }: EditSectionProps) {
  const { t } = useTranslation();
  const mode = useController({ control, name: "egress.mode" });
  const proxy = useController({ control, name: "egress.proxy" });
  const current = modes.find((m) => m === mode.field.value) ?? EgressMode.EgressDirect;
  return (
    <div className={s.body}>
      <SelectField
        label={t("machines.edit.egressMode")}
        description={t(`machines.edit.egressHint.${current}`)}
        options={modes.map((m) => ({ value: m, label: t(`machines.edit.egressModes.${m}`) }))}
        value={current}
        onChange={(v) => {
          mode.field.onChange(v);
          // Only a proxy has an address.
          if (v !== proxyMode) {
            proxy.field.onChange("");
            onProxyPasswordChange("");
          }
        }}
        error={errorText(mode.fieldState.error)}
      />
      {mode.field.value === EgressMode.EgressProxy && (
        <div className={s.row}>
          <TextField
            label={t("machines.edit.proxy")}
            description={t("machines.edit.proxyHint")}
            placeholder="http://user@proxy.example:3128"
            mono
            value={proxy.field.value}
            onChange={proxy.field.onChange}
            onBlur={proxy.field.onBlur}
            error={errorText(proxy.fieldState.error)}
          />
          {hasUser(proxy.field.value) && (
            <TextField
              label={t("machines.edit.proxyPassword")}
              description={t("machines.edit.proxyPasswordHint")}
              type="password"
              value={proxyPassword}
              onChange={onProxyPasswordChange}
            />
          )}
        </div>
      )}
    </div>
  );
}

export const egress: MachineEditSection = {
  id: "edit-egress",
  title: "machines.edit.sections.egress",
  fields: ["egress"],
  Component: Egress,
};
