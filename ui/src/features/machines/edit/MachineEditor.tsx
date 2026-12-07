import { ConfigEditor, type EditStart } from "../../config-editor";
import {
  useApi,
  useConfigVersion,
  useIdentities,
  useMachineConfig,
  useSaveMachineConfig,
  type MachineDetail,
  type MachineRow,
} from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { editSections } from "./registry";

export type { EditStart };

export interface MachineEditorProps {
  machine: MachineRow;
  detail: MachineDetail;
  start: EditStart;
  /** Editing ends: saved, or canceled. */
  onDone: () => void;
}

/**
 * A Machine's settings being edited, as a form or as YAML, both views of the
 * same configuration; save and cancel stay in reach at the bottom.
 */
export function MachineEditor({ machine, detail, start, onDone }: MachineEditorProps) {
  const { t } = useTranslation();
  const api = useApi();
  const identities = useIdentities();
  return (
    <ConfigEditor
      config={useMachineConfig(machine.name)}
      latestVersion={useConfigVersion(machine.name)}
      save={useSaveMachineConfig(machine.name)}
      fromYaml={(yaml) => api.machines.yamlToSettings(yaml)}
      toYaml={(yaml, settings) => api.machines.settingsToYaml(yaml, settings)}
      sections={editSections}
      sectionProps={{ machine, detail, identities: identities.data ?? [] }}
      texts={{
        yamlLabel: t("machines.edit.yamlLabel"),
        saved: t("machines.edit.saved", { name: machine.name }),
        savedHint: t("machines.edit.savedHint"),
        conflictTitle: t("machines.edit.conflictTitle"),
        conflictText: t("machines.edit.conflictText"),
        discardText: t("machines.edit.discardText", { name: machine.name }),
      }}
      start={start}
      onDone={onDone}
    />
  );
}
