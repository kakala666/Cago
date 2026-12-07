import type { Icon } from "../icons";
import s from "./NavRail.module.css";

export interface NavRailItem {
  key: string;
  label: string;
  icon: Icon;
  href: string;
  active: boolean;
}

export interface NavRailProps {
  /** Names the navigation for screen readers. */
  label: string;
  items: NavRailItem[];
}

/** The narrow navigation at the window's left edge. */
export function NavRail({ label, items }: NavRailProps) {
  return (
    <nav className={s.rail} aria-label={label}>
      {items.map(({ key, label: itemLabel, icon: ItemIcon, href, active }) => (
        <a
          key={key}
          className={s.item}
          href={href}
          title={itemLabel}
          aria-current={active ? "page" : undefined}
        >
          <ItemIcon />
          <span className={s.label}>{itemLabel}</span>
        </a>
      ))}
    </nav>
  );
}
