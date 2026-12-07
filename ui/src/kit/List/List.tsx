import { useEffect, useRef, type KeyboardEvent, type ReactNode } from "react";
import s from "./List.module.css";

export interface ListProps<T> {
  /** Names the list for screen readers. */
  label: string;
  items: readonly T[];
  getKey: (item: T) => string;
  selectedKey: string | undefined;
  /** Called when a row is clicked, or chosen with the arrow keys, Home or End. */
  onSelect: (key: string) => void;
  renderRow: (item: T) => ReactNode;
}

/**
 * A single-selection list: click a row, or move with the up and down arrow
 * keys. Only the selected row is in the tab order.
 */
export function List<T>({ label, items, getKey, selectedKey, onSelect, renderRow }: ListProps<T>) {
  const rows = useRef(new Map<string, HTMLDivElement>());
  const focusSelected = useRef(false);

  useEffect(() => {
    if (focusSelected.current && selectedKey !== undefined) {
      focusSelected.current = false;
      rows.current.get(selectedKey)?.focus();
    }
  }, [selectedKey]);

  const keys = items.map(getKey);
  const selectedIndex = selectedKey === undefined ? -1 : keys.indexOf(selectedKey);

  function onKeyDown(e: KeyboardEvent) {
    let next: number;
    switch (e.key) {
      case "ArrowDown":
        next = Math.min(selectedIndex + 1, keys.length - 1);
        break;
      case "ArrowUp":
        next = selectedIndex === -1 ? 0 : Math.max(selectedIndex - 1, 0);
        break;
      case "Home":
        next = 0;
        break;
      case "End":
        next = keys.length - 1;
        break;
      default:
        return;
    }
    e.preventDefault();
    const key = keys[next];
    if (key === undefined) return;
    if (key === selectedKey) {
      rows.current.get(key)?.focus();
      return;
    }
    focusSelected.current = true;
    onSelect(key);
  }

  return (
    <div className={s.list} role="listbox" aria-label={label} onKeyDown={onKeyDown}>
      {items.map((item, i) => {
        const key = keys[i] ?? "";
        const selected = key === selectedKey;
        return (
          <div
            key={key}
            ref={(el) => {
              if (el) rows.current.set(key, el);
              else rows.current.delete(key);
            }}
            className={s.row}
            role="option"
            aria-selected={selected}
            tabIndex={selected || (selectedIndex === -1 && i === 0) ? 0 : -1}
            onClick={() => {
              onSelect(key);
            }}
          >
            {renderRow(item)}
          </div>
        );
      })}
    </div>
  );
}

export interface ListRowProps {
  title: ReactNode;
  /** Shown at the end of the title line, as a status. */
  aside?: ReactNode;
  /** The second line, in smaller, quieter text; empty and false items are left out. */
  details?: ReactNode[];
  /** Below the details, as a Note of progress or of a failure. */
  footer?: ReactNode;
  /** Buttons at the row's end; using them does not select the row. */
  actions?: ReactNode;
}

/** The content of a list row: a title line, a line of details, and actions at its end. */
export function ListRow({ title, aside, details = [], footer, actions }: ListRowProps) {
  const shown = details.filter((d) => d !== undefined && d !== null && d !== false && d !== "");
  return (
    <div className={s.rowContent}>
      <div className={s.content}>
        <div className={s.titleLine}>
          <span className={s.title}>{title}</span>
          {aside}
        </div>
        {shown.length > 0 && (
          <div className={s.details}>
            {shown.map((d, i) => (
              <span key={i} className={s.detail}>
                {d}
              </span>
            ))}
          </div>
        )}
        {footer && <Controls>{footer}</Controls>}
      </div>
      {actions && <Controls className={s.actions}>{actions}</Controls>}
    </div>
  );
}

/** Holds controls inside a row: clicking or typing in them is theirs, not the row's. */
function Controls({ className, children }: { className?: string; children: ReactNode }) {
  return (
    <div
      className={className}
      onClick={(e) => {
        e.stopPropagation();
      }}
      onKeyDown={(e) => {
        e.stopPropagation();
      }}
    >
      {children}
    </div>
  );
}
