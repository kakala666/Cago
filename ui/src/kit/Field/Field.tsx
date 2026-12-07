import { Field } from "@base-ui/react/field";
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
