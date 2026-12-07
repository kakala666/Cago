import { useController } from "react-hook-form";
import { SelectField, TextField } from "../../../kit";
import { EgressMode, useProxyAccount, type EgressSettings } from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { errorText } from "./fieldText";
import { proxyPasswordShown } from "../../../lib/secretState";
import s from "./Edit.module.css";
import type { EditSectionProps, MachineEditSection } from "./types";

const modes = [EgressMode.EgressDirect, EgressMode.EgressProxy, EgressMode.EgressOffline] as const;
const proxyMode: string = EgressMode.EgressProxy;
const direct: EgressSettings = { mode: EgressMode.EgressDirect, proxy: "" };

function Egress({
  control,
  proxyPassword,
  onProxyPasswordChange,
  secretStatus,
  savedEgress = direct,
}: EditSectionProps) {
  const { t } = useTranslation();
  const mode = useController({ control, name: "egress.mode" });
  const proxy = useController({ control, name: "egress.proxy" });
  const current = modes.find((m) => m === mode.field.value) ?? EgressMode.EgressDirect;
  // Whether the address names a user, and another account than the one
  // saved, is the Go side's to say, as cagod decides it.
  const account = useProxyAccount(savedEgress, {
    mode: mode.field.value,
    proxy: proxy.field.value,
  }).data;
  const hasUser = account?.hasUser ?? false;
  // What saving would refuse in the Egress, said as soon as it is typed: by
  // the field it is about, in place of the same refusal from a save. Not
  // for an address yet to be typed.
  const problem = account?.problem ?? undefined;
  const modeProblem = problem?.field === "egress.mode" ? problem.message : undefined;
  const proxyProblem =
    problem !== undefined &&
    problem.field !== "egress.mode" &&
    (proxy.field.value !== "" || proxy.fieldState.isTouched)
      ? problem.message
      : undefined;
  // The password stored is for the proxy saved: another account needs its own.
  const stored = secretStatus && proxyPasswordShown(secretStatus);
  let passwordNote: string | undefined;
  if (secretStatus === undefined) passwordNote = undefined;
  else if (account?.passwordNeeded) {
    passwordNote = t("machines.edit.proxyPasswordNeeded");
  } else if (stored !== undefined) {
    passwordNote = t("machines.edit.proxyPasswordStored", { state: t(`secretStatus.${stored}`) });
  }
  // Whether saving deletes the password stored, unless there is known to be
  // none, or the note asking for another account's password says so.
  const shownNeeded =
    mode.field.value === EgressMode.EgressProxy && hasUser && account?.passwordNeeded === true;
  const dropped =
    account?.passwordDropped === true && stored !== undefined && stored !== "unset" && !shownNeeded;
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
        error={modeProblem ?? errorText(mode.fieldState.error)}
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
            error={proxyProblem ?? errorText(proxy.fieldState.error)}
          />
          {hasUser && (
            <TextField
              label={t("machines.edit.proxyPassword")}
              description={t("machines.edit.proxyPasswordHint")}
              secret
              value={proxyPassword}
              onChange={onProxyPasswordChange}
            />
          )}
        </div>
      )}
      {mode.field.value === EgressMode.EgressProxy && hasUser && passwordNote !== undefined && (
        <p>{passwordNote}</p>
      )}
      {dropped && <p>{t("machines.edit.proxyPasswordDropped")}</p>}
    </div>
  );
}

export const egress: MachineEditSection = {
  id: "edit-egress",
  title: "machines.edit.sections.egress",
  fields: ["egress"],
  Component: Egress,
};
