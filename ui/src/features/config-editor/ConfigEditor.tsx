import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query";
import { useBlocker } from "@tanstack/react-router";
import type { ParseKeys } from "i18next";
import { useEffect, useRef, useState, type ComponentType } from "react";
import {
  useForm,
  useWatch,
  type Control,
  type DefaultValues,
  type FieldValues,
  type Path,
  type PathValue,
} from "react-hook-form";
import {
  Button,
  Callout,
  ConfirmDialog,
  DetailSection,
  EditBar,
  Tabs,
  YamlEditor,
  useToast,
} from "../../kit";
import { ApiError, useApi, type Saved } from "../../lib/api";
import { isWithin, toFormPath } from "../../lib/fieldPath";
import { useTranslation } from "../../lib/i18n";
import s from "./ConfigEditor.module.css";

type View = "form" | "yaml";

/** How editing starts: in which view, and where. */
export interface EditStart {
  view: View;
  /** A top-level field of the YAML to put the cursor on, in the YAML view. */
  focus?: string;
}

/** A configuration to edit: its whole YAML, the form's part of it, its version. */
export interface EditableConfig<T> {
  yaml: string;
  settings: T;
  /** "" from a cagod that has no versions: saves are not checked. */
  version: string;
}

/**
 * A change the editor's own section made and cagod has already saved, as
 * setting a Secret: the form's fields it changed, and the version the
 * configuration is at with it.
 */
export interface OwnChange<T> {
  patch: Partial<T>;
  version: string;
}

/** What the editor gives every section of its form, besides its own props. */
export interface EditorBinding<T extends FieldValues> {
  /** The form's control: a section's fields bind to it with Controller. */
  control: Control<T>;
  /**
   * Runs op, a change saved at once (not with the form), and takes it in:
   * the form, the YAML and what counts as unchanged get its patch, and the
   * editor goes on from its version, which is then not another's change.
   * Rejects as op does.
   */
  applyOwnChange: (op: () => Promise<OwnChange<T>>) => Promise<void>;
}

/** A section of a configuration's form, as a registry lists it. */
export interface EditorSection<P> {
  /** Stable: the section index uses it. */
  id: string;
  /** The text key of its title. */
  title: ParseKeys;
  /**
   * The fields it edits, as form paths ("git", "ssh.keys"): an error about
   * one of them, or a field inside one, shows in this section.
   */
  fields: readonly string[];
  Component: ComponentType<P>;
}

/** The texts about what is edited; the rest are the editor's own. */
export interface EditorTexts {
  /** The YAML editor's label, the file's name ("machine.yaml"). */
  yamlLabel: string;
  /** The toast once saved, and its description if any. */
  saved: string;
  savedHint?: string;
  conflictTitle: string;
  conflictText: string;
  /** Asking whether to discard the changes. */
  discardText: string;
}

/**
 * Something edited beside the configuration and kept out of it, as a
 * Machine's proxy password, stored as a Secret once the settings are saved:
 * editing ends when that succeeds; if it fails, it may be retried or skipped.
 */
export interface AsideEdit<T> {
  /** Something is typed: editing has changes. */
  changed: boolean;
  /**
   * Stores it, given the settings to save; undefined if they leave nothing
   * to store. Asked before saving.
   */
  storeFor: (settings: T) => Promise<(() => Promise<void>) | undefined>;
  /** Forgets what is typed: editing starts over. */
  reset: () => void;
  /** The texts when storing it fails: the title, and the button that gives up on it. */
  failedTitle: string;
  skipLabel: string;
}

export interface ConfigEditorProps<T extends FieldValues, S extends { control: Control<T> }> {
  /** The configuration, read afresh when editing starts. */
  config: UseQueryResult<EditableConfig<T>>;
  /** The version the configuration was last known to be at, by reads, saves and events. */
  latestVersion: string | undefined;
  /**
   * Saves a YAML text at a version; resolves to the new version, and a
   * warning if the save left something undone, which editing then shows
   * before it ends.
   */
  save: UseMutationResult<Saved, ApiError, { yaml: string; version: string }>;
  /** The form's part of a YAML text. */
  fromYaml: (yaml: string) => Promise<T>;
  /** The YAML text with the form's settings written in. */
  toYaml: (yaml: string, settings: T) => Promise<string>;
  /** The form's sections; each is given sectionProps and the editor's binding. */
  sections: readonly EditorSection<S>[];
  /** What the sections are given besides the editor's binding. */
  sectionProps: Omit<S, keyof EditorBinding<T>>;
  texts: EditorTexts;
  /** What is edited beside the configuration, if anything. */
  aside?: AsideEdit<T>;
  start: EditStart;
  /** Editing ends: saved, or canceled. */
  onDone: () => void;
}

/**
 * A configuration being edited, as a form or as YAML, both views of the
 * same text; save and cancel stay in reach at the bottom. Machines and
 * Identities are edited with it, each with its own sections.
 */
export function ConfigEditor<T extends FieldValues, S extends { control: Control<T> }>(
  props: ConfigEditorProps<T, S>,
) {
  const { t } = useTranslation();
  const { config } = props;
  // Read once: a later read, as after the UI reloads everything, does not
  // undo the edit. Only reloading on request, which discards it, starts over.
  const [initial, setInitial] = useState<EditableConfig<T> | undefined>(undefined);
  const [generation, setGeneration] = useState(0);
  if (initial === undefined && config.isSuccess) setInitial(config.data);

  async function reload() {
    const fresh = await config.refetch();
    if (fresh.data === undefined) return;
    props.aside?.reset();
    setInitial(fresh.data);
    setGeneration((g) => g + 1);
  }

  if (config.isError && initial === undefined) {
    return (
      <Callout
        tone="error"
        title={t("edit.loadFailed")}
        action={<Button onClick={props.onDone}>{t("edit.cancel")}</Button>}
      >
        {config.error.message}
      </Callout>
    );
  }
  if (initial === undefined) return null;
  return <Editor key={generation} {...props} initial={initial} onReload={reload} />;
}

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

/** The line of a top-level field of a YAML text, from 1; the last line if it has none. */
function lineOfKey(text: string, key: string): number {
  const lines = text.split("\n");
  const i = lines.findIndex((l) => l.startsWith(`${key}:`));
  return i >= 0 ? i + 1 : Math.max(1, lines.length - (lines.at(-1) === "" ? 1 : 0));
}

function Editor<T extends FieldValues, S extends { control: Control<T> }>({
  latestVersion: latest,
  save,
  fromYaml,
  toYaml,
  sections,
  sectionProps,
  texts,
  aside,
  start,
  onDone,
  initial,
  onReload,
}: ConfigEditorProps<T, S> & {
  initial: EditableConfig<T>;
  /** Reads the configuration again and starts over from it. */
  onReload: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const api = useApi();
  const toast = useToast();
  // What counts as unchanged, and the version saves go at: as read, and
  // then with the editor's own changes saved at once.
  const [base, setBase] = useState(initial);
  // cagod refused the save: the configuration changed since it was read.
  const [refused, setRefused] = useState(false);
  // An own change is being saved: the version it brings is not another's.
  const [owning, setOwning] = useState(false);
  // Or an event says so first. A version of its own save is not another's;
  // an older cagod has no versions, and does not check.
  const changedElsewhere =
    refused ||
    (base.version !== "" &&
      latest !== undefined &&
      latest !== base.version &&
      latest !== save.data?.version &&
      !save.isPending &&
      !owning);
  const form = useForm<T>({ defaultValues: initial.settings as DefaultValues<T> });
  const values = useWatch({ control: form.control }) as T;
  const [view, setView] = useState<View>(start.view);
  const [yaml, setYaml] = useState(initial.yaml);
  const [yamlError, setYamlError] = useState<ApiError | undefined>(undefined);
  const [busy, setBusy] = useState(false);
  const [confirmCancel, setConfirmCancel] = useState(false);
  // An error about no field the form shows, shown above it. No change to a
  // field says it is put right, so it stays until the next save or switch.
  const [topError, setTopError] = useState<{ title: string; message: string } | undefined>();
  // The settings are saved, but storing what is edited beside them failed:
  // why, and the step to retry.
  const [asideFailure, setAsideFailure] = useState<
    { message: string; retry: () => Promise<void> } | undefined
  >();
  const [storingAside, setStoringAside] = useState(false);
  // Saved, but the save left something undone: what, and how to do it by
  // hand; editing ends once the user has read it.
  const [savedWarning, setSavedWarning] = useState<string | undefined>();
  const [focusLine] = useState(() =>
    start.focus === undefined ? undefined : lineOfKey(initial.yaml, start.focus),
  );
  // The YAML and the form's settings last made to agree.
  const synced = useRef({ yaml: initial.yaml, settings: initial.settings });
  const done = useRef(false);
  // The fields with an error from the last save or conversion, and their
  // values then: an error goes once its field's value changes, as the user
  // may have put it right; the next save says again if not.
  const fieldErrors = useRef<{ path: Path<T>; value: unknown }[]>([]);
  useEffect(() => {
    const now = fieldErrors.current;
    const stale = now.filter((e) => !same(form.getValues(e.path), e.value));
    if (stale.length === 0) return;
    fieldErrors.current = now.filter((e) => !stale.includes(e));
    form.clearErrors(stale.map((e) => e.path));
  }, [values, form]);

  const dirty = yaml !== base.yaml || !same(values, base.settings) || aside?.changed === true;
  const blocker = useBlocker({
    shouldBlockFn: () => dirty && !done.current,
    enableBeforeUnload: () => dirty && !done.current,
    withResolver: true,
  });

  const sectionOf = (path: string) =>
    sections.find((sec) => sec.fields.some((f) => isWithin(path, f)));

  /** Shows err where it belongs: by its field or line, or above the form. */
  function showError(err: unknown, title: string) {
    const e = err instanceof ApiError ? err : new ApiError("internal", String(err));
    const path = e.field === undefined ? undefined : toFormPath(e.field);
    if (view === "form" && path !== undefined && sectionOf(path) !== undefined) {
      const at = path as Path<T>;
      fieldErrors.current = [
        ...fieldErrors.current.filter((f) => f.path !== at),
        { path: at, value: form.getValues(at) },
      ];
      form.setError(at, { message: e.message }, { shouldFocus: true });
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
    fieldErrors.current = [];
    form.clearErrors();
    try {
      const next = await toYaml(yaml, settings);
      synced.current = { yaml: next, settings };
      setYaml(next);
      return next;
    } catch (err) {
      showError(err, t("edit.convertFailed"));
      return undefined;
    }
  }

  /** Reads the YAML's changes into the form; false if they cannot be. */
  async function readYaml(): Promise<boolean> {
    if (yaml === synced.current.yaml) return true;
    try {
      const settings = await fromYaml(yaml);
      synced.current = { yaml, settings };
      fieldErrors.current = [];
      form.reset(settings);
      setYamlError(undefined);
      return true;
    } catch (err) {
      showError(err, t("edit.convertFailed"));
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

  async function applyOwnChange(op: () => Promise<OwnChange<T>>) {
    // Changed elsewhere already: that stays to be dealt with first.
    const adopt = !changedElsewhere;
    setOwning(true);
    try {
      const { patch, version } = await op();
      if (!adopt) return;
      const baseSettings = { ...base.settings, ...patch };
      const baseYaml = await toYaml(base.yaml, baseSettings);
      const settings = { ...synced.current.settings, ...patch };
      const next = await toYaml(synced.current.yaml, settings);
      synced.current = { yaml: next, settings };
      setYaml(next);
      setBase({ yaml: baseYaml, settings: baseSettings, version });
      for (const [k, v] of Object.entries(patch)) {
        form.setValue(k as Path<T>, v as PathValue<T, Path<T>>);
      }
    } finally {
      setOwning(false);
    }
  }

  /** Editing ends, the settings saved. */
  function finish() {
    done.current = true;
    toast({ title: texts.saved, description: texts.savedHint });
    onDone();
  }

  /**
   * Stores what is edited beside the settings, once they are saved: then
   * editing ends; if it fails, the user may try again.
   */
  async function storeAside(store: () => Promise<void>) {
    setStoringAside(true);
    try {
      await store();
      finish();
    } catch (err) {
      setAsideFailure({ message: err instanceof Error ? err.message : String(err), retry: store });
    } finally {
      setStoringAside(false);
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
      let store: (() => Promise<void>) | undefined;
      try {
        store = await aside?.storeFor(settings);
      } catch (err) {
        showError(err, t("edit.saveFailed"));
        return;
      }
      save.mutate(
        { yaml: text, version: base.version },
        {
          onSuccess: (saved) => {
            if (store === undefined) {
              if (saved.warning === undefined) {
                finish();
                return;
              }
              done.current = true;
              setSavedWarning(saved.warning);
              return;
            }
            // What is stored beside replaces what the warning is about (as
            // a new proxy password replaces the old one).
            // Saved: leaving now loses only what is beside the settings.
            done.current = true;
            void storeAside(store);
          },
          onError: (err) => {
            if (err.code === "config-changed") setRefused(true);
            else showError(err, t("edit.saveFailed"));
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
    toast({ title: t("edit.copied") });
  }

  const props = { ...sectionProps, control: form.control, applyOwnChange } as unknown as S;
  const working = busy || save.isPending || owning || storingAside;

  return (
    <div className={s.body}>
      {aside !== undefined && asideFailure !== undefined && (
        <Callout
          tone="error"
          title={aside.failedTitle}
          action={
            <>
              <Button disabled={storingAside} onClick={onDone}>
                {aside.skipLabel}
              </Button>
              <Button
                variant="primary"
                disabled={storingAside}
                onClick={() => {
                  setAsideFailure(undefined);
                  void storeAside(asideFailure.retry);
                }}
              >
                {t("edit.retry")}
              </Button>
            </>
          }
        >
          {asideFailure.message}
        </Callout>
      )}
      {savedWarning !== undefined && (
        <Callout
          tone="warning"
          title={t("edit.savedWithWarning")}
          action={
            <Button variant="primary" onClick={finish}>
              {t("edit.done")}
            </Button>
          }
        >
          {savedWarning}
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
          title={texts.conflictTitle}
          action={
            <>
              <Button disabled={working} onClick={() => void copyYaml()}>
                {t("edit.copyYaml")}
              </Button>
              <Button variant="primary" disabled={working} onClick={() => void onReload()}>
                {t("edit.reload")}
              </Button>
            </>
          }
        >
          {texts.conflictText}
        </Callout>
      )}
      <Tabs
        label={t("edit.tabsLabel")}
        value={view}
        onChange={(next) => void switchTo(next)}
        tabs={[
          {
            value: "form",
            label: t("edit.form"),
            content: sections.map((sec) => (
              <DetailSection key={sec.id} id={sec.id} title={t(sec.title)}>
                <sec.Component {...props} />
              </DetailSection>
            )),
          },
          {
            value: "yaml",
            label: t("edit.yaml"),
            content: (
              <YamlEditor
                label={texts.yamlLabel}
                value={yaml}
                onChange={(next) => {
                  setYaml(next);
                  setYamlError(undefined);
                }}
                error={yamlError && { message: yamlError.message, line: yamlError.line }}
                focusLine={focusLine}
                lineLabel={(line) => t("edit.line", { line })}
              />
            ),
          },
        ]}
      />
      <EditBar label={t("edit.barLabel")} status={dirty ? t("edit.unsaved") : t("edit.noChanges")}>
        <Button
          disabled={working}
          onClick={() => {
            if (dirty) setConfirmCancel(true);
            else onDone();
          }}
        >
          {t("edit.cancel")}
        </Button>
        <Button
          variant="primary"
          disabled={
            working ||
            !dirty ||
            changedElsewhere ||
            asideFailure !== undefined ||
            savedWarning !== undefined
          }
          onClick={() => void onSave()}
        >
          {t("edit.save")}
        </Button>
      </EditBar>
      <ConfirmDialog
        open={confirmCancel || blocker.status === "blocked"}
        title={t("edit.discardTitle")}
        confirmLabel={t("edit.discard")}
        cancelLabel={t("edit.keepEditing")}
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
        <p>{texts.discardText}</p>
      </ConfirmDialog>
    </div>
  );
}
