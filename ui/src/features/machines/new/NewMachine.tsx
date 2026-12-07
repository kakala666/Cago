import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useForm, type Path } from "react-hook-form";
import {
  Button,
  Callout,
  ChoiceList,
  Dialog,
  FieldHint,
  FieldGroup,
  Note,
  Tag,
  TextField,
  useToast,
} from "../../../kit";
import {
  ApiError,
  queryKeys,
  useApi,
  useCreateMachine,
  useIdentities,
  useMachines,
  useTemplates,
  useWritesBlocked,
  type MachineSettings,
  type NewMachineConfig,
  type TemplateRow,
} from "../../../lib/api";
import { isWithin, toFormPath } from "../../../lib/fieldPath";
import { useTranslation } from "../../../lib/i18n";
import { useSaveErrors } from "../../../lib/saveErrors";
import { IdentityField, mountsSection, resourcesSection, toolsSection } from "../edit";
import s from "./NewMachine.module.css";

export interface NewMachineProps {
  /** The Template chosen when it opens, "" for a blank Machine. */
  template: string;
  onClose: () => void;
  /** The Machine was created. */
  onCreated: (name: string) => void;
}

type Step = "template" | "name" | "settings";

/** The sections of the form the wizard shows, after the Identity. */
const sections = [resourcesSection, toolsSection, mountsSection];
const settingsFields = ["identity", ...sections.flatMap((x) => x.fields)];

/** What the settings were filled in from: the Template, and the YAML made from it. */
interface Base {
  template: string;
  config: NewMachineConfig;
}

/**
 * The new-machine wizard: a Template or blank, then the name, then the
 * common settings; it creates the Machine in one step, from the whole
 * configuration. Secrets and the proxy password are not asked for here.
 */
export function NewMachine({ template: initial, onClose, onCreated }: NewMachineProps) {
  const { t, i18n } = useTranslation();
  const api = useApi();
  const toast = useToast();
  const blocked = useWritesBlocked();
  const templates = useTemplates();
  const identities = useIdentities();
  const machines = useMachines();
  const create = useCreateMachine();
  const form = useForm<MachineSettings>();
  // cagod's errors about the settings, each until its setting changes.
  const settingErrors = useSaveErrors(form);

  const [step, setStep] = useState<Step>("template");
  const [template, setTemplate] = useState(initial);
  const [name, setName] = useState("");
  const [displayName, setDisplayName] = useState("");
  // Said once Next was pressed, or once something is typed.
  const [nameTouched, setNameTouched] = useState(false);
  const [nameError, setNameError] = useState<string | undefined>(undefined);
  const [displayError, setDisplayError] = useState<string | undefined>(undefined);
  const [base, setBase] = useState<Base | undefined>(undefined);
  const [error, setError] = useState<string | undefined>(undefined);
  const [busy, setBusy] = useState(false);

  const taken = (machines.data ?? []).map((m) => m.name);
  const check = useQuery({
    queryKey: queryKeys.nameCheck(name, taken),
    queryFn: () => api.machines.checkName(name, taken),
    placeholderData: keepPreviousData,
  });

  function fail(err: unknown) {
    const e = err instanceof ApiError ? err : new ApiError("internal", String(err));
    const field = e.field === undefined ? undefined : toFormPath(e.field);
    if (field === "name") {
      setNameError(e.message);
      setStep("name");
    } else if (field === "displayName") {
      setDisplayError(e.message);
      setStep("name");
    } else if (field !== undefined && settingsFields.some((f) => isWithin(field, f))) {
      settingErrors.set(field as Path<MachineSettings>, e.message);
      setStep("settings");
    } else {
      setError(e.message);
    }
  }

  async function next() {
    setError(undefined);
    if (step === "template") {
      setStep("name");
      return;
    }
    setBusy(true);
    try {
      if (step === "name") await toSettings();
      else await createMachine();
    } catch (err) {
      fail(err);
    } finally {
      setBusy(false);
    }
  }

  /** Checks the name, then fills the settings in from the Template, unless they already are. */
  async function toSettings() {
    setNameTouched(true);
    setNameError(undefined);
    setDisplayError(undefined);
    const checked = await api.machines.checkName(name, taken);
    if (checked.problem) {
      setNameError(checked.message);
      return;
    }
    const config = await api.templates.newMachine(template, checked.name);
    // The same Template: what was changed in the settings stays.
    if (base?.template !== template) {
      settingErrors.forget();
      form.reset(config.settings);
    }
    setBase({ template, config });
    setStep("settings");
  }

  async function createMachine() {
    if (base === undefined) return;
    settingErrors.forget();
    form.clearErrors();
    const settings = { ...form.getValues(), displayName: displayName.trim() };
    const yaml = await api.machines.settingsToYaml(base.config.yaml, settings);
    const created = await create.mutateAsync(yaml);
    toast({
      title: t("machines.new.created", { name: created.name }),
      description: t("machines.new.createdHint"),
    });
    onCreated(created.name);
  }

  const description = (lead: string) => (
    <>
      <p>{t("machines.new.step", { n: ["template", "name", "settings"].indexOf(step) + 1 })}</p>
      <p>{lead}</p>
    </>
  );

  let body;
  let lead;
  if (step === "template") {
    lead = t("machines.new.templateHint");
    body = (
      <TemplateStep
        templates={templates.data?.templates}
        loadError={templates.error?.message}
        language={i18n.language}
        value={template}
        onChange={setTemplate}
      />
    );
  } else if (step === "name") {
    lead = t("machines.new.nameHint");
    const shown = nameTouched || name !== "" ? check.data : undefined;
    const problem = nameError ?? (shown?.problem ? shown.message : undefined);
    const suggestion = nameError === undefined ? shown?.suggestion : undefined;
    body = (
      <>
        <TextField
          label={t("machines.new.name")}
          description={t("machines.new.nameDescription")}
          mono
          value={name}
          onChange={(v) => {
            setName(v);
            setNameTouched(true);
            setNameError(undefined);
          }}
          error={problem}
        />
        {problem === undefined && shown?.name && shown.name !== name && (
          <FieldHint role="status">{t("machines.new.savedAs", { name: shown.name })}</FieldHint>
        )}
        {suggestion && (
          <div>
            <Button
              variant="quiet"
              onClick={() => {
                setName(suggestion);
                setNameError(undefined);
              }}
            >
              {t("machines.new.use", { name: suggestion })}
            </Button>
          </div>
        )}
        <TextField
          label={t("machines.edit.displayName")}
          description={t("machines.edit.displayNameHint")}
          value={displayName}
          onChange={(v) => {
            setDisplayName(v);
            setDisplayError(undefined);
          }}
          error={displayError}
        />
      </>
    );
  } else {
    lead = t("machines.new.settingsHint");
    const props = {
      control: form.control,
      identities: identities.data ?? [],
      proxyPassword: "",
      onProxyPasswordChange: () => undefined,
    };
    const dropped = base?.config.droppedIdentity;
    body = (
      <>
        {dropped && (
          <Callout
            tone="warning"
            title={t("machines.new.droppedIdentity", { identity: dropped })}
          />
        )}
        <FieldGroup legend label={t("machines.edit.identity")}>
          <IdentityField control={form.control} identities={identities.data ?? []} />
        </FieldGroup>
        {sections.map((sec) => (
          <FieldGroup key={sec.id} legend label={t(sec.title)}>
            <sec.Component {...props} />
          </FieldGroup>
        ))}
        <FieldHint>{t("machines.new.secretsLater")}</FieldHint>
      </>
    );
  }

  return (
    <Dialog
      open
      wide={step === "settings"}
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={t("machines.new.title")}
      description={description(lead)}
      submitLabel={step === "settings" ? t("machines.new.create") : t("machines.new.next")}
      cancelLabel={t("machines.new.cancel")}
      secondary={
        step === "template"
          ? undefined
          : {
              label: t("machines.new.back"),
              onClick: () => {
                setError(undefined);
                setStep(step === "settings" ? "name" : "template");
              },
            }
      }
      busy={busy || blocked}
      error={error}
      onSubmit={() => void next()}
    >
      {blocked && <Callout tone="warning" title={t("cagod.mismatchWrites")} />}
      <div className={s.body}>{body}</div>
    </Dialog>
  );
}

function TemplateStep({
  templates,
  loadError,
  language,
  value,
  onChange,
}: {
  templates: TemplateRow[] | undefined;
  loadError: string | undefined;
  language: string;
  value: string;
  onChange: (template: string) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <ChoiceList
        label={t("machines.new.templateLabel")}
        value={value}
        onChange={onChange}
        choices={[
          { value: "", title: t("machines.new.blank"), description: t("machines.new.blankHint") },
          ...(templates ?? []).map((tpl) => ({
            value: tpl.name,
            title: tpl.name,
            description: templateDescription(tpl, language),
            aside: tpl.builtIn ? <Tag>{t("machines.new.builtIn")}</Tag> : undefined,
          })),
        ]}
      />
      {loadError !== undefined && (
        <Note tone="error">{t("machines.new.templatesFailed", { message: loadError })}</Note>
      )}
    </>
  );
}

/** A Template's description in the UI's language, or the one it has. */
export function templateDescription(tpl: TemplateRow, language: string): string {
  return language.startsWith("zh") && tpl.descriptionZh !== ""
    ? tpl.descriptionZh
    : tpl.description;
}
