import { ConfigEditor } from "../../config-editor";
import {
  useApi,
  useIdentityConfig,
  useIdentityVersion,
  useSaveIdentityConfig,
} from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import { identityEditSections } from "./sections";

export interface IdentityEditorProps {
  identity: string;
  /** Editing ends: saved, or canceled. */
  onDone: () => void;
}

/** An Identity's configuration being edited, as a form or as YAML. */
export function IdentityEditor({ identity, onDone }: IdentityEditorProps) {
  const { t } = useTranslation();
  const api = useApi();
  return (
    <ConfigEditor
      config={useIdentityConfig(identity)}
      latestVersion={useIdentityVersion(identity)}
      save={useSaveIdentityConfig(identity)}
      fromYaml={(yaml) => api.identities.yamlToSettings(yaml)}
      toYaml={(yaml, settings) => api.identities.settingsToYaml(yaml, settings)}
      sections={identityEditSections}
      sectionProps={{ identity }}
      texts={{
        yamlLabel: t("identities.edit.yamlLabel"),
        saved: t("identities.edit.saved", { name: identity }),
        savedHint: t("identities.edit.savedHint"),
        conflictTitle: t("identities.edit.conflictTitle"),
        conflictText: t("identities.edit.conflictText"),
        discardText: t("identities.edit.discardText", { name: identity }),
      }}
      start={{ view: "form" }}
      onDone={onDone}
    />
  );
}
