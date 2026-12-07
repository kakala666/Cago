import { InfoDialog, ShortcutTable } from "../kit";
import { useTranslation } from "../lib/i18n";
import { shortcuts, shownKeys } from "./shortcuts";

/** Ctrl+/: every shortcut of the registry, with the browser's stand-ins said. */
export function ShortcutsPanel({
  open,
  onOpenChange,
  inBrowser,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  inBrowser: boolean;
}) {
  const { t } = useTranslation();
  const standIns = inBrowser ? shortcuts.filter((s) => s.browserKeys) : [];
  return (
    <InfoDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t("shortcuts.title")}
      closeLabel={t("shortcuts.closePanel")}
    >
      <ShortcutTable
        label={t("shortcuts.title")}
        rows={shortcuts.map((s) => ({
          key: s.id,
          chords: shownKeys(s, inBrowser),
          label: t(s.labelKey),
        }))}
      />
      {standIns.map((s) => (
        <p key={s.id}>
          {t("shortcuts.browserStandIn", {
            standIn: s.browserKeys?.join(" ") ?? "",
            keys: s.keys.join(" "),
          })}
        </p>
      ))}
    </InfoDialog>
  );
}
