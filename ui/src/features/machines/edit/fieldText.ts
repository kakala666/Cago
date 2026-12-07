import type { FieldError } from "react-hook-form";

/** A field's error message for a kit field: undefined when it has none. */
export function errorText(error: FieldError | undefined): string | undefined {
  return error === undefined ? undefined : (error.message ?? "");
}
