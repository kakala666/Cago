import { Field } from "@base-ui/react/field";
import { Switch } from "@base-ui/react/switch";
import { useId, type ReactNode } from "react";
import { cx } from "../cx";
import s from "./Field.module.css";

export interface TextAreaFieldProps {
  label: string;
  /** Says what to enter, under the label. */
  description?: string;
  placeholder?: string;
  value: string;
  onChange: (value: string) => void;
  /** Marks the field invalid and says why, under it. */
  error?: string;
  disabled?: boolean;
  rows?: number;
}

/** A labelled multi-line text field, with its description and error. */
export function TextAreaField({
  label,
  description,
  placeholder,
  value,
  onChange,
  error,
  disabled,
  rows = 4,
}: TextAreaFieldProps) {
  return (
    <Field.Root className={s.field} invalid={error !== undefined} disabled={disabled}>
      <Field.Label className={s.label}>{label}</Field.Label>
      {description && (
        <Field.Description className={s.description}>{description}</Field.Description>
      )}
      <Field.Control
        className={s.control}
        render={<textarea rows={rows} spellCheck={false} />}
        placeholder={placeholder}
        value={value}
        onValueChange={onChange}
      />
      <Field.Error className={s.error} match={true}>
        {error}
      </Field.Error>
    </Field.Root>
  );
}

export interface TextFieldProps {
  label: string;
  /** Says what to enter, under the label. */
  description?: string;
  placeholder?: string;
  value: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  /** Marks the field invalid and says why, under it. */
  error?: string;
  disabled?: boolean;
  /** numeric: a whole number, with the keyboard for one. */
  inputMode?: "text" | "numeric";
  /** Codes, names, paths or sizes: monospaced. */
  mono?: boolean;
  /** A password or another secret: what is typed is not shown. */
  secret?: boolean;
  /** Values to pick from as one types; any other may be entered too. */
  suggestions?: readonly SelectOption[];
  /** A control beside the field, such as a button to browse for its value. */
  action?: ReactNode;
}

/** A labelled one-line text field, with its description and error. */
export function TextField({
  label,
  description,
  placeholder,
  value,
  onChange,
  onBlur,
  error,
  disabled,
  inputMode = "text",
  mono = false,
  secret = false,
  suggestions,
  action,
}: TextFieldProps) {
  const listId = useId();
  const control = (
    <Field.Control
      className={cx(s.control, s.line, mono && s.mono)}
      type={secret ? "password" : "text"}
      placeholder={placeholder}
      value={value}
      inputMode={inputMode}
      spellCheck={false}
      autoComplete={secret ? "new-password" : "off"}
      list={suggestions && listId}
      onValueChange={onChange}
      onBlur={onBlur}
    />
  );
  return (
    <Field.Root className={s.field} invalid={error !== undefined} disabled={disabled}>
      <Field.Label className={s.label}>{label}</Field.Label>
      {description && (
        <Field.Description className={s.description}>{description}</Field.Description>
      )}
      {action ? (
        <span className={s.withAction}>
          {control}
          {action}
        </span>
      ) : (
        control
      )}
      {suggestions && (
        <datalist id={listId}>
          {suggestions.map((o) => (
            <option key={o.value} value={o.value} label={o.label} />
          ))}
        </datalist>
      )}
      <Field.Error className={s.error} match={true}>
        {error}
      </Field.Error>
    </Field.Root>
  );
}

export interface SelectOption {
  value: string;
  label: string;
}

export interface SelectFieldProps {
  label: string;
  description?: string;
  options: readonly SelectOption[];
  value: string;
  onChange: (value: string) => void;
  error?: string;
  disabled?: boolean;
}

/** A labelled choice of one of a short list of options. */
export function SelectField({
  label,
  description,
  options,
  value,
  onChange,
  error,
  disabled,
}: SelectFieldProps) {
  return (
    <Field.Root className={s.field} invalid={error !== undefined} disabled={disabled}>
      <Field.Label className={s.label}>{label}</Field.Label>
      {description && (
        <Field.Description className={s.description}>{description}</Field.Description>
      )}
      <Field.Control
        className={cx(s.control, s.line)}
        render={
          <select>
            {options.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        }
        value={value}
        onValueChange={(v) => {
          onChange(v);
        }}
      />
      <Field.Error className={s.error} match={true}>
        {error}
      </Field.Error>
    </Field.Root>
  );
}

export interface SwitchFieldProps {
  label: string;
  description?: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
  error?: string;
  disabled?: boolean;
}

/** A labelled on/off setting. */
export function SwitchField({
  label,
  description,
  checked,
  onChange,
  error,
  disabled,
}: SwitchFieldProps) {
  return (
    <Field.Root className={s.field} invalid={error !== undefined} disabled={disabled}>
      <Field.Label className={s.switchLabel}>
        <Switch.Root className={s.switch} checked={checked} onCheckedChange={onChange}>
          <Switch.Thumb className={s.thumb} />
        </Switch.Root>
        {label}
      </Field.Label>
      {description && (
        <Field.Description className={s.description}>{description}</Field.Description>
      )}
      <Field.Error className={s.error} match={true}>
        {error}
      </Field.Error>
    </Field.Root>
  );
}

export interface FieldGroupProps {
  /** Names the group for screen readers; shown as its heading with legend. */
  label: string;
  legend?: boolean;
  /** A line under it, as between the items of a list. */
  divided?: boolean;
  children: ReactNode;
}

/** Fields that belong together, as one item of a list in a form. */
export function FieldGroup({ label, legend = false, divided = false, children }: FieldGroupProps) {
  return (
    <fieldset className={cx(s.group, divided && s.divided)} aria-label={label}>
      {legend && <legend className={s.legend}>{label}</legend>}
      {children}
    </fieldset>
  );
}

export interface FieldHintProps {
  children: ReactNode;
  /** status: read out when it appears, as a note that something changed. */
  role?: "status";
}

/** A line of explanation in a form, not tied to one field. */
export function FieldHint({ children, role }: FieldHintProps) {
  return (
    <p className={s.hint} role={role}>
      {children}
    </p>
  );
}
