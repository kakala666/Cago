import { useController, useFormState, useWatch } from "react-hook-form";
import { Code, FieldGroup, FieldHint, Note, SelectField, SwitchField, Tag } from "../../../kit";
import {
  useToolPlan,
  type MachineSettings,
  type ToolOption,
  type ToolPlan,
  type ToolSettings,
} from "../../../lib/api";
import { useTranslation } from "../../../lib/i18n";
import s from "./Edit.module.css";
import type { EditSectionProps, MachineEditSection } from "./types";

/** How a Tool's row reads: one of the default Tools while they are on, or one to choose. */
type RowKind = "default" | "choose";

function Tools({ control }: EditSectionProps) {
  const { t } = useTranslation();
  const values = useWatch({ control }) as MachineSettings;
  const plan = useToolPlan(values);
  const tools = useController({ control, name: "tools" });
  const defaults = useController({ control, name: "defaultTools" });
  const { errors } = useFormState({ control, name: "tools" });
  const chosen = tools.field.value;

  /** Sets the configuration's entry for a Tool; null removes it. */
  function setEntry(name: string, entry: ToolSettings | null) {
    const i = chosen.findIndex((x) => x.name === name);
    if (entry === null) tools.field.onChange(chosen.filter((x) => x.name !== name));
    else if (i < 0) tools.field.onChange([...chosen, entry]);
    else tools.field.onChange(chosen.with(i, entry));
  }

  const options = plan.data?.options ?? [];
  // A Tool the configuration names but no longer defined still shows, to remove.
  const unknown: ToolOption[] = chosen
    .filter((c) => !options.some((o) => o.name === c.name))
    .map((c) => ({
      name: c.name,
      description: "",
      default: false,
      preinstalled: false,
      versions: [],
      requires: [],
      updatable: false,
    }));
  const toolErrors = Array.isArray(errors.tools)
    ? (errors.tools as ({ message?: string } | undefined)[])
        .map((e) => e?.message)
        .filter((m): m is string => m !== undefined)
    : [];
  const row = (o: ToolOption, kind: RowKind) => (
    <ToolRow
      key={o.name}
      option={o}
      kind={kind}
      entry={chosen.find((c) => c.name === o.name)}
      plan={plan.data}
      onChange={(entry) => {
        setEntry(o.name, entry);
      }}
    />
  );

  return (
    <div className={s.body}>
      {plan.data?.problem && (
        <Note tone="error" title={t("machines.edit.toolsProblem")}>
          {plan.data.problem.message}
        </Note>
      )}
      {toolErrors.map((m) => (
        <Note key={m} tone="error">
          {m}
        </Note>
      ))}
      <FieldGroup label={t("machines.edit.defaultTools")} legend>
        <SwitchField
          label={t("machines.edit.installDefaultTools")}
          description={t("machines.edit.defaultToolsHint")}
          checked={defaults.field.value}
          onChange={defaults.field.onChange}
        />
        {options
          .filter((o) => o.default)
          .map((o) => row(o, defaults.field.value ? "default" : "choose"))}
      </FieldGroup>
      <FieldGroup label={t("machines.edit.moreTools")} legend>
        {[...options.filter((o) => !o.default), ...unknown].map((o) => row(o, "choose"))}
      </FieldGroup>
    </div>
  );
}

function ToolRow({
  option,
  kind,
  entry,
  plan,
  onChange,
}: {
  option: ToolOption;
  kind: RowKind;
  /** The configuration's entry for it, if it names it. */
  entry: ToolSettings | undefined;
  plan: ToolPlan | undefined;
  onChange: (entry: ToolSettings | null) => void;
}) {
  const { t } = useTranslation();
  const installed = kind === "default" || entry !== undefined;
  const requiredBy = plan?.dependencies.find((d) => d.name === option.name)?.requiredBy ?? [];
  const current = entry ?? { name: option.name, version: "", update: false };
  return (
    <div className={s.tool}>
      {kind === "default" ? (
        <div>
          <Code>{option.name}</Code> <Tag>{t("machines.edit.installedByDefault")}</Tag>
          {option.description && <FieldHint>{option.description}</FieldHint>}
        </div>
      ) : (
        <SwitchField
          label={option.name}
          description={option.description || undefined}
          checked={entry !== undefined}
          onChange={(on) => {
            onChange(on ? current : null);
          }}
        />
      )}
      {!installed && requiredBy.length > 0 && (
        <FieldHint>{t("machines.edit.comesWith", { tools: requiredBy.join(", ") })}</FieldHint>
      )}
      {installed && (option.versions.length > 0 || option.updatable) && (
        <div className={s.switches}>
          {option.versions.length > 0 && (
            <SelectField
              label={t("machines.edit.toolVersion", { name: option.name })}
              options={[
                {
                  value: "",
                  label: t("machines.edit.defaultVersion", { version: option.versions[0] }),
                },
                ...option.versions.map((v) => ({ value: v, label: v })),
              ]}
              value={current.version}
              onChange={(version) => {
                onChange({ ...current, version });
              }}
            />
          )}
          {option.updatable && (
            <SwitchField
              label={t("machines.edit.toolUpdate", { name: option.name })}
              checked={current.update}
              onChange={(update) => {
                onChange({ ...current, update });
              }}
            />
          )}
        </div>
      )}
    </div>
  );
}

export const tools: MachineEditSection = {
  id: "edit-tools",
  title: "machines.edit.sections.tools",
  fields: ["defaultTools", "tools"],
  Component: Tools,
};
