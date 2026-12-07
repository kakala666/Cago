import { useBlocker } from "@tanstack/react-router";
import { useRef, useState } from "react";
import { useForm, useWatch, type Path } from "react-hook-form";
import {
  Button,
  Callout,
  ConfirmDialog,
  DetailSection,
  EditBar,
  Tabs,
  YamlEditor,
  useToast,
} from "../../../kit";
import {
  ApiError,
  EgressMode,
  useApi,
  useConfigVersion,
  useIdentities,
  useMachineConfig,
  useSaveMachineConfig,
  type IdentityRow,
  type MachineConfig,
  type MachineDetail,
  type MachineRow,
  type MachineSettings,
} from "../../../lib/api";
import { toFormPath } from "../../../lib/fieldPath";
import { useTranslation } from "../../../lib/i18n";
import { hasUser } from "./proxy";
import { editSections, sectionOf } from "./registry";
import s from "./Edit.module.css";

type View = "form" | "yaml";

/** How editing starts: in which view, and where. */
export interface EditStart {
  view: View;
  /** A top-level field of machine.yaml to put the cursor on, in the YAML view. */
  focus?: string;
}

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
export function MachineEditor(props: MachineEditorProps) {
  const { t } = useTranslation();
  const config = useMachineConfig(props.machine.name);
  const identities = useIdentities();
  // Read once: a later read, as after the UI reloads everything, does not
  // undo the edit. Only reloading on request, which discards it, starts over.
  const [initial, setInitial] = useState<MachineConfig | undefined>(undefined);
  const [generation, setGeneration] = useState(0);
  if (initial === undefined && config.isSuccess) setInitial(config.data);

  async function reload() {
    const fresh = await config.refetch();
    if (fresh.data === undefined) return;
    setInitial(fresh.data);
    setGeneration((g) => g + 1);
  }

  if (config.isError && initial === undefined) {
    return (
      <Callout
        tone="error"
        title={t("machines.edit.loadFailed")}
        action={<Button onClick={props.onDone}>{t("machines.edit.cancel")}</Button>}
      >
        {config.error.message}
      </Callout>
    );
  }
  if (initial === undefined) return null;
  return (
    <Editor
      key={generation}
      {...props}
      initial={initial}
      identities={identities.data ?? []}
      onReload={reload}
    />
  );
}

const same = (a: MachineSettings, b: MachineSettings) => JSON.stringify(a) === JSON.stringify(b);

/** The line of a top-level field of a YAML text, from 1; the last line if it has none. */
function lineOfKey(text: string, key: string): number {
  const lines = text.split("\n");
  const i = lines.findIndex((l) => l.startsWith(`${key}:`));
  return i >= 0 ? i + 1 : Math.max(1, lines.length - (lines.at(-1) === "" ? 1 : 0));
}

function Editor({
  machine,
  detail,
  start,
  onDone,
  initial,
  identities,
  onReload,
}: MachineEditorProps & {
  initial: MachineConfig;
  identities: IdentityRow[];
  /** Reads the configuration again and starts over from it. */
  onReload: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const toast = useToast();
  const save = useSaveMachineConfig(machine.name);
  // cagod refused the save: the configuration changed since it was read.
  const [refused, setRefused] = useState(false);
  // Or an event says so first. A version of its own save is not another's;
  // an older cagod has no versions, and does not check.
  const latest = useConfigVersion(machine.name);
  const changedElsewhere =
    refused ||
    (initial.version !== "" &&
      latest !== undefined &&
      latest !== initial.version &&
      latest !== save.data &&
      !save.isPending);
  const form = useForm<MachineSettings>({ defaultValues: initial.settings });
  const values = useWatch({ control: form.control }) as MachineSettings;
  const [view, setView] = useState<View>(start.view);
  const [yaml, setYaml] = useState(initial.yaml);
  const [yamlError, setYamlError] = useState<ApiError | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [confirmCancel, setConfirmCancel] = useState(false);
  // The proxy password typed: stored as a secret once the settings are saved.
  const [proxyPassword, setProxyPassword] = useState("");
  // An error about no field the form shows, shown above it.
  const [topError, setTopError] = useState<{ title: string; message: string } | undefined>();
  // The settings are saved, but storing the proxy password failed: why.
  const [passwordFailure, setPasswordFailure] = useState<string | undefined>();
  const [storingPassword, setStoringPassword] = useState(false);
  const [focusLine] = useState(() =>
    start.focus === undefined ? undefined : lineOfKey(initial.yaml, start.focus),
  );
  // The YAML and the form's settings last made to agree.
  const synced = useRef({ yaml: initial.yaml, settings: initial.settings });
  const done = useRef(false);

  const dirty = yaml !== initial.yaml || !same(values, initial.settings) || proxyPassword !== "";
  const blocker = useBlocker({
    shouldBlockFn: () => dirty && !done.current,
    enableBeforeUnload: () => dirty && !done.current,
    withResolver: true,
  });

  /** Shows err where it belongs: by its field or line, or as a toast. */
  function showError(err: unknown, title: string) {
    const e = err instanceof ApiError ? err : new ApiError("internal", String(err));
    const path = e.field === undefined ? undefined : toFormPath(e.field);
    if (view === "form" && path !== undefined && sectionOf(path) !== undefined) {
      form.setError(path as Path<MachineSettings>, { message: e.message }, { shouldFocus: true });
      return;
    }
    if (e.field !== undefined || e.line !== undefined) {
      // About the YAML, or a field the form does not cover: shown in the YAML.
      setYamlError(e);
      setView("yaml");
      return;
    }
    setTopError({ title, message: e.message });
  }

  /** The YAML with the form's changes written in; undefined if they cannot be. */
  async function currentYaml(): Promise<string | undefined> {
    const settings = form.getValues();
    if (same(settings, synced.current.settings)) return yaml;
    form.clearErrors();
    try {
      const next = await api.machines.settingsToYaml(yaml, settings);
      synced.current = { yaml: next, settings };
      setYaml(next);
      return next;
    } catch (err) {
      showError(err, t("machines.edit.convertFailed"));
      return undefined;
    }
  }

  /** Reads the YAML's changes into the form; false if they cannot be. */
  async function readYaml(): Promise<boolean> {
    if (yaml === synced.current.yaml) return true;
    try {
      const settings = await api.machines.yamlToSettings(yaml);
      synced.current = { yaml, settings };
      form.reset(settings);
      setYamlError(undefined);
      return true;
    } catch (err) {
      showError(err, t("machines.edit.convertFailed"));
      return false;
    }
  }

  async function switchTo(next: View) {
    setBusy(true);
    try {
      const ok = next === "yaml" ? (await currentYaml()) !== undefined : await readYaml();
      if (ok) setView(next);
    } finally {
      setBusy(false);
    }
  }

  /** Editing ends, the settings saved. */
  function finish() {
    done.current = true;
    toast({
      title: t("machines.edit.saved", { name: machine.name }),
      description: t("machines.edit.savedHint"),
    });
    onDone();
  }

  /**
   * Stores the proxy password, once the settings with its proxy are saved:
   * then editing ends; if it fails, the user may try again.
   */
  async function storePassword(password: string) {
    setStoringPassword(true);
    try {
      await api.machines.setProxyPassword(machine.name, password);
      finish();
    } catch (err) {
      setPasswordFailure(err instanceof Error ? err.message : String(err));
    } finally {
      setStoringPassword(false);
    }
  }

  async function onSave() {
    setBusy(true);
    setTopError(undefined);
    try {
      const text = view === "form" ? await currentYaml() : yaml;
      if (text === undefined) return;
      setYamlError(undefined);
      const settings = synced.current.yaml === text ? synced.current.settings : values;
      const password =
        settings.egress.mode === EgressMode.EgressProxy && hasUser(settings.egress.proxy)
          ? proxyPassword
          : "";
      save.mutate(
        { yaml: text, version: initial.version },
        {
          onSuccess: () => {
            if (password === "") {
              finish();
              return;
            }
            // Saved: leaving now loses only the password.
            done.current = true;
            void storePassword(password);
          },
          onError: (err) => {
            if (err.code === "config-changed") setRefused(true);
            else showError(err, t("machines.edit.saveFailed"));
          },
        },
      );
    } finally {
      setBusy(false);
    }
  }

  /** Puts the YAML, with the form's changes, on the clipboard, to keep them. */
  async function copyYaml() {
    const text = view === "form" ? await currentYaml() : yaml;
    if (text === undefined) return;
    await api.system.copyText(text);
    toast({ title: t("machines.edit.copied") });
  }

  const sectionProps = {
    control: form.control,
    machine,
    detail,
    identities,
    proxyPassword,
    onProxyPasswordChange: setProxyPassword,
  };
  const working = busy || save.isPending || storingPassword;

  return (
    <div className={s.body}>
      {passwordFailure !== undefined && (
        <Callout
          tone="error"
          title={t("machines.edit.passwordFailed")}
          action={
            <>
              <Button disabled={storingPassword} onClick={onDone}>
                {t("machines.edit.skipPassword")}
              </Button>
              <Button
                variant="primary"
                disabled={storingPassword}
                onClick={() => {
                  setPasswordFailure(undefined);
                  void storePassword(proxyPassword);
                }}
              >
                {t("machines.edit.retry")}
              </Button>
            </>
          }
        >
          {passwordFailure}
        </Callout>
      )}
      {topError !== undefined && (
        <Callout tone="error" title={topError.title}>
          {topError.message}
        </Callout>
      )}
      {changedElsewhere && (
        <Callout
          tone={refused ? "error" : "warning"}
          title={t("machines.edit.conflictTitle")}
          action={
            <>
              <Button disabled={working} onClick={() => void copyYaml()}>
                {t("machines.edit.copyYaml")}
              </Button>
              <Button variant="primary" disabled={working} onClick={() => void onReload()}>
                {t("machines.edit.reload")}
              </Button>
            </>
          }
        >
          {t("machines.edit.conflictText")}
        </Callout>
      )}
      <Tabs
        label={t("machines.edit.tabsLabel")}
        value={view}
        onChange={(next) => void switchTo(next)}
        tabs={[
          {
            value: "form",
            label: t("machines.edit.form"),
            content: editSections.map((sec) => (
              <DetailSection key={sec.id} id={sec.id} title={t(sec.title)}>
                <sec.Component {...sectionProps} />
              </DetailSection>
            )),
          },
          {
            value: "yaml",
            label: t("machines.edit.yaml"),
            content: (
              <YamlEditor
                label={t("machines.edit.yamlLabel")}
                value={yaml}
                onChange={(next) => {
                  setYaml(next);
                  setYamlError(undefined);
                }}
                error={yamlError && { message: yamlError.message, line: yamlError.line }}
                focusLine={focusLine}
                lineLabel={(line) => t("machines.edit.line", { line })}
              />
            ),
          },
        ]}
      />
      <EditBar
        label={t("machines.edit.barLabel")}
        status={dirty ? t("machines.edit.unsaved") : t("machines.edit.noChanges")}
      >
        <Button
          disabled={working}
          onClick={() => {
            if (dirty) setConfirmCancel(true);
            else onDone();
          }}
        >
          {t("machines.edit.cancel")}
        </Button>
        <Button
          variant="primary"
          disabled={working || !dirty || changedElsewhere || passwordFailure !== undefined}
          onClick={() => void onSave()}
        >
          {t("machines.edit.save")}
        </Button>
      </EditBar>
      <ConfirmDialog
        open={confirmCancel || blocker.status === "blocked"}
        title={t("machines.edit.discardTitle")}
        confirmLabel={t("machines.edit.discard")}
        cancelLabel={t("machines.edit.keepEditing")}
        tone="default"
        onConfirm={() => {
          done.current = true;
          setConfirmCancel(false);
          if (blocker.status === "blocked") blocker.proceed();
          else onDone();
        }}
        onOpenChange={(open) => {
          if (open) return;
          setConfirmCancel(false);
          if (blocker.status === "blocked") blocker.reset();
        }}
      >
        <p>{t("machines.edit.discardText", { name: machine.name })}</p>
      </ConfirmDialog>
    </div>
  );
}
