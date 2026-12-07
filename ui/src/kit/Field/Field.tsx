import { Field } from "@base-ui/react/field";
import { Switch } from "@base-ui/react/switch";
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
}: TextFieldProps) {
  return (
    <Field.Root className={s.field} invalid={error !== undefined} disabled={disabled}>
      <Field.Label className={s.label}>{label}</Field.Label>
      {description && (
        <Field.Description className={s.description}>{description}</Field.Description>
      )}
      <Field.Control
        className={cx(s.control, s.line, mono && s.mono)}
        placeholder={placeholder}
        value={value}
        type={secret ? "password" : "text"}
        inputMode={inputMode}
        spellCheck={false}
        autoComplete="off"
        onValueChange={onChange}
        onBlur={onBlur}
      />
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
