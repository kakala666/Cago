// A stand-in for the kit's YamlEditor in page tests: jsdom cannot type into
// CodeMirror, so tests type into a plain text area with the same props.
import type { YamlEditorProps } from "../kit";

export function FakeYamlEditor({
  label,
  value,
  onChange,
  error,
  focusLine,
  lineLabel,
}: YamlEditorProps) {
  return (
    <div>
      <textarea
        aria-label={label}
        value={value}
        data-focus-line={focusLine}
        aria-invalid={error ? true : undefined}
        onChange={(e) => {
          onChange(e.target.value);
        }}
      />
      {error && (
        <p role="alert">
          {error.line !== undefined && lineLabel?.(error.line)} {error.message}
        </p>
      )}
    </div>
  );
}
