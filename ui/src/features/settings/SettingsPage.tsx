import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import {
  BusyIcon,
  Button,
  Callout,
  Code,
  ConfirmDialog,
  DetailPage,
  DetailSection,
  FolderIcon,
  Note,
  Segmented,
  SinglePane,
  TextAreaField,
} from "../../kit";
import {
  ApiError,
  LanguageChoice,
  MachineState,
  queryKeys,
  useApi,
  useMachines,
  useSetLanguage,
  useSettings,
  useUIPrefs,
  useWritesBlocked,
  type Settings,
  type StorageMove,
} from "../../lib/api";
import { isWithin, toFormPath } from "../../lib/fieldPath";
import { formatBytes } from "../../lib/format";
import { useTranslation } from "../../lib/i18n";
import s from "./SettingsPage.module.css";

/** Cago's own settings: the image mirrors and where the storage is. */
export function SettingsPage() {
  const { t } = useTranslation();
  const settings = useSettings();

  let body;
  if (settings.isPending) {
    body = null;
  } else if (settings.isError) {
    body = (
      <Callout tone="error" title={t("settings.loadFailed")}>
        {settings.error.message}
      </Callout>
    );
  } else {
    body = (
      <>
        <ImageMirrors saved={settings.data.imageMirrors} version={settings.data.version} />
        <Storage dir={settings.data.storageDir} />
      </>
    );
  }
  return (
    <SinglePane>
      <DetailPage title={t("settings.title")}>
        {/* The UI's own: there even without cagod. */}
        <UILanguage />
        {body}
      </DetailPage>
    </SinglePane>
  );
}

/**
 * The UI's language: the system's, or one chosen, which the whole UI
 * switches to at once. The command line is not affected.
 */
function UILanguage() {
  const { t } = useTranslation();
  const prefs = useUIPrefs();
  const set = useSetLanguage();
  const language = prefs.data?.language;
  if (language === undefined) return null;
  const options = [
    { value: LanguageChoice.LanguageSystem, label: t("settings.language.system") },
    { value: LanguageChoice.LanguageChinese, label: t("settings.language.zh") },
    { value: LanguageChoice.LanguageEnglish, label: t("settings.language.en") },
  ];
  return (
    <DetailSection title={t("settings.language.title")}>
      <p>{t("settings.language.description")}</p>
      <div className={s.language}>
        <Segmented
          label={t("settings.language.title")}
          options={options}
          value={(set.isPending ? set.variables : undefined) ?? language.choice}
          onChange={(choice) => {
            set.mutate(choice);
          }}
          disabled={language.fromEnv || set.isPending}
        />
      </div>
      {language.fromEnv && <p>{t("settings.language.fromEnv")}</p>}
      {set.isError && (
        <Callout tone="error" title={t("settings.language.failed")}>
          {set.error.message}
        </Callout>
      )}
    </DetailSection>
  );
}

const lines = (text: string) => text.split("\n");

/**
 * The image mirrors, edited as lines of text and saved as a whole, at the
 * version of the settings they were read at.
 */
function ImageMirrors({ saved, version }: { saved: string[]; version: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const queryClient = useQueryClient();
  const savedText = saved.join("\n");
  const writesBlocked = useWritesBlocked();
  // The text being edited; undefined while it is what is saved.
  const [draft, setDraft] = useState<string | undefined>(undefined);
  const save = useMutation<string, ApiError, string>({
    mutationFn: (text) => api.settings.setImageMirrors(lines(text), version),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: queryKeys.settings });
      setDraft(undefined);
    },
  });
  // Read the settings again, keeping the text, which can then be saved.
  const reload = useMutation({
    mutationFn: () => queryClient.invalidateQueries({ queryKey: queryKeys.settings }),
    onSuccess: () => {
      save.reset();
    },
  });
  const text = draft ?? savedText;
  const changedElsewhere = save.error?.code === "config-changed";
  const fieldError =
    save.error instanceof ApiError &&
    save.error.field !== undefined &&
    isWithin(toFormPath(save.error.field), "imageMirrors")
      ? save.error.message
      : undefined;

  return (
    <DetailSection title={t("settings.mirrors.title")}>
      <TextAreaField
        label={t("settings.mirrors.label")}
        description={t("settings.mirrors.description")}
        placeholder={t("settings.mirrors.placeholder")}
        value={text}
        onChange={(v) => {
          setDraft(v);
          save.reset();
        }}
        error={fieldError}
        disabled={save.isPending}
      />
      {changedElsewhere && (
        <Callout
          tone="error"
          title={t("settings.mirrors.conflictTitle")}
          action={
            <Button
              disabled={reload.isPending}
              onClick={() => {
                reload.mutate();
              }}
            >
              {t("settings.mirrors.reload")}
            </Button>
          }
        >
          {t("settings.mirrors.conflictText")}
        </Callout>
      )}
      {save.isError && fieldError === undefined && !changedElsewhere && (
        <Callout tone="error" title={t("settings.mirrors.saveFailed")}>
          {save.error.message}
        </Callout>
      )}
      <div className={s.actions}>
        <Button
          variant="primary"
          disabled={
            draft === undefined ||
            draft === savedText ||
            save.isPending ||
            changedElsewhere ||
            writesBlocked
          }
          onClick={() => {
            save.mutate(text);
          }}
        >
          {t("settings.mirrors.save")}
        </Button>
        {save.isSuccess && <span role="status">{t("settings.mirrors.saved")}</span>}
      </div>
    </DetailSection>
  );
}

/** The states in which a machine's disk is in use, so the storage cannot move. */
const holdsDisk: ReadonlySet<MachineState> = new Set([
  MachineState.MachineRunning,
  MachineState.MachineStarting,
  MachineState.MachineStopping,
]);

/**
 * Where the storage is, and moving it to a folder the user picks, once they
 * confirm what the move does.
 */
function Storage({ dir }: { dir: string }) {
  const { t } = useTranslation();
  const api = useApi();
  const queryClient = useQueryClient();
  const machines = useMachines();
  const writesBlocked = useWritesBlocked();
  // A machine starting or stopping holds its disk as one running does.
  const running = (machines.data ?? []).filter((m) => holdsDisk.has(m.state)).map((m) => m.name);
  // The folder moved to, once confirmed.
  const [target, setTarget] = useState<string | undefined>(undefined);
  // The folder chosen, while the move is being confirmed.
  const [asking, setAsking] = useState<string | undefined>(undefined);
  const move = useMutation({
    mutationFn: (to: string) => api.settings.moveStorage(to),
    onSuccess: (next: Settings) => {
      queryClient.setQueryData(queryKeys.settings, next);
    },
  });
  const choose = useMutation({
    mutationFn: () => api.settings.chooseStorageDir(),
    onSuccess: (chosen) => {
      if (chosen !== "") setAsking(chosen);
    },
  });
  const busy = choose.isPending || move.isPending;
  const failure = move.error ?? choose.error;

  return (
    <DetailSection
      title={t("settings.storage.title")}
      aside={
        <Button
          icon={<FolderIcon size="sm" />}
          disabled={busy || running.length > 0 || !machines.isSuccess || writesBlocked}
          onClick={() => {
            move.reset();
            choose.mutate();
          }}
        >
          {t("settings.storage.move")}
        </Button>
      }
    >
      <p>{t("settings.storage.description")}</p>
      <p>
        {t("settings.storage.current")} <Code>{dir}</Code>
      </p>
      {running.length > 0 && (
        <Callout
          tone="warning"
          title={t("settings.storage.stopFirst", { machines: running.join(", ") })}
        />
      )}
      {move.isPending && target !== undefined && (
        <div className={s.progress} role="status">
          <BusyIcon size="sm" />
          <span>{t("settings.storage.moving", { dir: target })}</span>
          <span>{t("settings.storage.movingHint")}</span>
        </div>
      )}
      {move.isSuccess && (
        <p role="status">{t("settings.storage.moved", { dir: move.data.storageDir })}</p>
      )}
      {failure && (
        <Callout tone="error" title={t("settings.storage.moveFailed")}>
          {failure.message}
        </Callout>
      )}
      {asking !== undefined && (
        <ConfirmMove
          from={dir}
          to={asking}
          onCancel={() => {
            setAsking(undefined);
          }}
          onConfirm={() => {
            setAsking(undefined);
            setTarget(asking);
            move.mutate(asking);
          }}
        />
      )}
    </DetailSection>
  );
}

/**
 * Asks before moving the storage to a folder, saying from where to where, and
 * whether it is renamed (the same disk) or copied, and how much. The move
 * runs on the page: confirming closes the dialog at once. Closing it while
 * the size is measured stops the measuring.
 */
function ConfirmMove({
  from,
  to,
  onCancel,
  onConfirm,
}: {
  from: string;
  to: string;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const plan = useQuery<StorageMove, ApiError>({
    queryKey: ["storage-move", to],
    queryFn: ({ signal }) => api.settings.planStorageMove(to, signal),
    // Asked afresh each time: the disks change.
    gcTime: 0,
    staleTime: 0,
  });

  let what;
  if (plan.isPending) {
    what = <Note tone="busy">{t("settings.storage.confirm.measuring")}</Note>;
  } else if (plan.isSuccess) {
    const { planned, sameDisk, measured, size } = plan.data;
    let text = t("settings.storage.confirm.copyUnmeasured");
    // A cagod too old to plan the move cannot say which it does.
    if (!planned) text = t("settings.storage.confirm.unplanned");
    else if (sameDisk) text = t("settings.storage.confirm.rename");
    else if (measured) text = t("settings.storage.confirm.copy", { size: formatBytes(size) });
    what = <p>{text}</p>;
  }
  return (
    <ConfirmDialog
      open
      onOpenChange={(open) => {
        if (!open) onCancel();
      }}
      title={t("settings.storage.confirm.title")}
      confirmLabel={t("settings.storage.confirm.move")}
      cancelLabel={t("settings.storage.confirm.cancel")}
      tone="default"
      busy={!plan.isSuccess}
      error={plan.error?.message}
      onConfirm={onConfirm}
    >
      <p>
        {t("settings.storage.confirm.from")} <Code>{from}</Code>
      </p>
      <p>
        {t("settings.storage.confirm.to")} <Code>{to}</Code>
      </p>
      {what}
      <p>{t("settings.storage.confirm.noStart")}</p>
    </ConfirmDialog>
  );
}
