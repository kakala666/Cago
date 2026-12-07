// Errors cagod gave about a form's fields when it refused a save: each goes
// once its field's value changes, as the user may have put it right (the
// next save says again if not); other fields keep theirs.

import { useEffect, useMemo, useRef } from "react";
import { useWatch, type FieldValues, type Path, type UseFormReturn } from "react-hook-form";

export interface SaveErrors<T extends FieldValues> {
  /** Shows cagod's error about the field at path, until its value changes. */
  set: (path: Path<T>, message: string, options?: { shouldFocus: boolean }) => void;
  /** Forgets the errors set, as when the form's errors are cleared or it is reset. */
  forget: () => void;
}

/** Errors about form's fields from a save, which go once their field is changed. */
export function useSaveErrors<T extends FieldValues>(form: UseFormReturn<T>): SaveErrors<T> {
  const values = useWatch({ control: form.control });
  // The fields with an error, and their values when it was given.
  const held = useRef<{ path: Path<T>; value: unknown }[]>([]);
  useEffect(() => {
    const now = held.current;
    const stale = now.filter((e) => !same(form.getValues(e.path), e.value));
    if (stale.length === 0) return;
    held.current = now.filter((e) => !stale.includes(e));
    form.clearErrors(stale.map((e) => e.path));
  }, [values, form]);

  return useMemo(
    () => ({
      set(path, message, options) {
        held.current = [
          ...held.current.filter((e) => e.path !== path),
          { path, value: form.getValues(path) },
        ];
        form.setError(path, { message }, options);
      },
      forget() {
        held.current = [];
      },
    }),
    [form],
  );
}

const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
