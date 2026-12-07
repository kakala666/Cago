import { Fragment } from "react";
import s from "./Keys.module.css";

export interface KeysProps {
  /** Key combinations as shown, such as "Ctrl+K"; several are alternatives. */
  chords: readonly string[];
}

/** Keys to press: each key of a combination as a key cap, the combinations side by side. */
export function Keys({ chords }: KeysProps) {
  return (
    <span className={s.keys}>
      {chords.map((chord, i) => (
        <Fragment key={chord}>
          {i > 0 && " "}
          <span className={s.chord}>
            {chordKeys(chord).map((key, j) => (
              <Fragment key={j}>
                {j > 0 && <span className={s.plus}>+</span>}
                <kbd className={s.key}>{key}</kbd>
              </Fragment>
            ))}
          </span>
        </Fragment>
      ))}
    </span>
  );
}

/** "Ctrl+K" as ["Ctrl", "K"]; a "+" key stays itself ("Ctrl++"). */
function chordKeys(chord: string): string[] {
  return chord.length > 1 ? chord.split(/\+(?=.)/) : [chord];
}

export interface ShortcutHintProps {
  chords: readonly string[];
  label: string;
  onClick: () => void;
}

/** A shortcut named in the status bar: its keys and what it does, which a click does too. */
export function ShortcutHint({ chords, label, onClick }: ShortcutHintProps) {
  return (
    <button type="button" className={s.hint} onClick={onClick}>
      <Keys chords={chords} /> {label}
    </button>
  );
}

export interface ShortcutTableProps {
  /** Names the table for screen readers. */
  label: string;
  rows: readonly { key: string; chords: readonly string[]; label: string }[];
}

/** Shortcuts, one per row: their keys, then what they do. */
export function ShortcutTable({ label, rows }: ShortcutTableProps) {
  return (
    <table className={s.table} aria-label={label}>
      <tbody>
        {rows.map((r) => (
          <tr key={r.key}>
            <td className={s.keysCell}>
              <Keys chords={r.chords} />
            </td>
            <td>{r.label}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
