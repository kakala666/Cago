import { useState } from "react";
import { ConfigEditor, type EditStart } from "../../config-editor";
import {
  EgressMode,
  useApi,
  useConfigVersion,
  useIdentities,
  useMachineConfig,
  useMachineDetail,
  useMachineSecretStatus,
  useSaveMachineConfig,
  useSetProxyPassword,
  type EgressSettings,
  type MachineRow,
} from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { editSections } from "./registry";

export type { EditStart };

export interface MachineEditorProps {
  machine: MachineRow;
  start: EditStart;
  /** Editing ends: saved, or canceled. */
  onDone: () => void;
}

/**
 * A Machine's settings being edited, as a form or as YAML, both views of the
 * same configuration; save and cancel stay in reach at the bottom.
 */
export function MachineEditor({ machine, start, onDone }: MachineEditorProps) {
  const { t } = useTranslation();
  const api = useApi();
  const identities = useIdentities();
  const secretStatus = useMachineSecretStatus(machine.name);
  const storePassword = useSetProxyPassword(machine.name);
  const saved = useMachineDetail(machine.name).data?.egress;
  // The Egress saved, whose proxy the password stored is for.
  const savedEgress: EgressSettings = {
    mode: saved?.mode ?? EgressMode.EgressDirect,
    proxy: saved?.proxy ?? "",
  };
  // The proxy password typed: stored as a secret once the settings are saved.
  const [proxyPassword, setProxyPassword] = useState("");
  return (
    <ConfigEditor
      config={useMachineConfig(machine.name)}
      latestVersion={useConfigVersion(machine.name)}
      save={useSaveMachineConfig(machine.name)}
      fromYaml={(yaml) => api.machines.yamlToSettings(yaml)}
      toYaml={(yaml, settings) => api.machines.settingsToYaml(yaml, settings)}
      sections={editSections}
      sectionProps={{
        identities: identities.data ?? [],
        proxyPassword,
        onProxyPasswordChange: setProxyPassword,
        secretStatus,
        savedEgress,
      }}
      texts={{
        yamlLabel: t("machines.edit.yamlLabel"),
        saved: t("machines.edit.saved", { name: machine.name }),
        savedHint: t("machines.edit.savedHint"),
        conflictTitle: t("machines.edit.conflictTitle"),
        conflictText: t("machines.edit.conflictText"),
        discardText: t("machines.edit.discardText", { name: machine.name }),
      }}
      aside={{
        changed: proxyPassword !== "",
        // A password is stored only for a proxy whose address names a user.
        storeFor: async (settings) =>
          proxyPassword !== "" &&
          (await api.machines.proxyAccount(savedEgress, settings.egress)).hasUser
            ? async () => {
                await storePassword.mutateAsync(proxyPassword);
              }
            : undefined,
        reset: () => {
          setProxyPassword("");
        },
        failedTitle: t("machines.edit.passwordFailed"),
        skipLabel: t("machines.edit.skipPassword"),
      }}
      start={start}
      onDone={onDone}
    />
  );
}
