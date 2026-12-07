// Field paths: the Go side names a field of a configuration as machine.yaml
// nests it, with indexes in brackets ("mounts[1].host", "imageMirrors[0]");
// forms (React Hook Form) name it with dots only ("mounts.1.host"). This is
// the one place that turns one into the other.

/** A field path as the Go side writes it, in the form's notation. */
export function toFormPath(goPath: string): string {
  return goPath.replace(/\[(\d+)\]/g, ".$1");
}

/** A form's field path as the Go side writes it. */
export function toGoPath(formPath: string): string {
  return formPath.replace(/\.(\d+)(?=\.|$)/g, "[$1]");
}

/**
 * Whether the field at path (in the form's notation) is field or lies
 * inside it: "mounts.1.host" lies inside "mounts" and "mounts.1".
 */
export function isWithin(path: string, field: string): boolean {
  return path === field || path.startsWith(field + ".");
}
