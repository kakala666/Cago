import type { ReactNode } from "react";
import s from "./Table.module.css";

export interface TableColumn<T> {
  key: string;
  header: string;
  cell: (row: T) => ReactNode;
  /** A column of codes, addresses or paths: monospaced. */
  mono?: boolean;
  /** Takes the room left; the others take what they need. */
  grow?: boolean;
}

export interface TableProps<T> {
  /** What the table lists, for screen readers. */
  label: string;
  columns: TableColumn<T>[];
  rows: readonly T[];
  getKey: (row: T) => string;
}

/** Rows of the same kind, in columns under hairlines. */
export function Table<T>({ label, columns, rows, getKey }: TableProps<T>) {
  return (
    <table className={s.table} aria-label={label}>
      <thead>
        <tr>
          {columns.map((c) => (
            <th key={c.key} scope="col" className={s.th} data-grow={c.grow || undefined}>
              {c.header}
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((r) => (
          <tr key={getKey(r)} className={s.tr}>
            {columns.map((c) => (
              <td key={c.key} className={s.td} data-mono={c.mono || undefined}>
                {c.cell(r)}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** Content laid out in a table cell: side by side, wrapping. */
export function CellGroup({ children }: { children: ReactNode }) {
  return <div className={s.group}>{children}</div>;
}

/** Content laid out in a table cell: one under the other. */
export function CellStack({ children }: { children: ReactNode }) {
  return <div className={s.stack}>{children}</div>;
}
