import { useId } from "react";
import type { Icon } from "../icons";
import s from "./NavRail.module.css";

/**
 * A mark on a navigation item: quiet, a small dot, when all is well; warning
 * or error, a count that stands out, when something needs the user.
 */
export interface NavRailMark {
  tone: "quiet" | "warning" | "error";
  /** What the mark means, for screen readers and as a tooltip. */
  label: string;
  /** How many things need attention; shown on a warning or error mark. */
  count?: number;
}

export interface NavRailItem {
  key: string;
  label: string;
  icon: Icon;
  href: string;
  active: boolean;
  mark?: NavRailMark;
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
      {items.map(({ key, ...item }) => (
        <NavRailLink key={key} {...item} />
      ))}
    </nav>
  );
}

/** One item: named by its label, described by its mark. */
function NavRailLink({ label, icon: ItemIcon, href, active, mark }: Omit<NavRailItem, "key">) {
  const markId = useId();
  return (
    <a
      className={s.item}
      href={href}
      title={label}
      aria-label={label}
      aria-describedby={mark && markId}
      aria-current={active ? "page" : undefined}
    >
      <span className={s.iconWrap}>
        <ItemIcon />
        {mark && (
          <span
            id={markId}
            className={s.mark}
            data-tone={mark.tone}
            role="img"
            aria-label={mark.label}
            title={mark.label}
          >
            {mark.tone !== "quiet" && mark.count}
          </span>
        )}
      </span>
      <span className={s.label}>{label}</span>
    </a>
  );
}
