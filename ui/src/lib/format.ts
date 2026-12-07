// Numbers as the UI shows them.

/** n bytes in binary units with one decimal, as the CLI shows them: "150.0 MiB". */
export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  let v = n / 1024;
  for (const unit of ["KiB", "MiB", "GiB"]) {
    if (v < 1024) return `${v.toFixed(1)} ${unit}`;
    v /= 1024;
  }
  return `${v.toFixed(1)} TiB`;
}
