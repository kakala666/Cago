import { useRef, type CSSProperties, type KeyboardEvent, type ReactNode } from "react";
import { CloseIcon, CollapseIcon, ExpandIcon } from "../icons";
import s from "./Dock.module.css";

export interface DockTab {
  key: string;
  label: string;
  /** Beside the label, as how its content is doing. */
  status?: ReactNode;
}

export interface DockProps {
  /** The dock's name, as "Terminals". */
  label: string;
  tabs: readonly DockTab[];
  activeKey: string | undefined;
  onSelect: (key: string) => void;
  onClose: (key: string) => void;
  /** The close button's label for a tab. */
  closeLabel: (tab: DockTab) => string;
  /** Whether the content shows, under the tabs. */
  expanded: boolean;
  onExpandedChange: (expanded: boolean) => void;
  expandLabel: string;
  collapseLabel: string;
  /** The content's height in pixels, which the user drags. */
  height: number;
  onHeightChange: (height: number) => void;
  resizeLabel: string;
  /** What shows without tabs. */
  empty?: ReactNode;
  /** A DockPanel for each tab, in any order. */
  children: ReactNode;
}

/** The smallest content height, and the share of the window it may take at most. */
const minHeight = 120;
const maxShare = 0.8;
const keyStep = 24;

function clampHeight(h: number): number {
  return Math.round(Math.max(minHeight, Math.min(h, window.innerHeight * maxShare)));
}

/**
 * A panel docked along the bottom of the content: tabs, each with its own
 * content, which can be dragged taller or shorter, collapsed to its tabs and
 * expanded again. Every tab's content stays mounted; only the active one shows.
 */
export function Dock({
  label,
  tabs,
  activeKey,
  onSelect,
  onClose,
  closeLabel,
  expanded,
  onExpandedChange,
  expandLabel,
  collapseLabel,
  height,
  onHeightChange,
  resizeLabel,
  empty,
  children,
}: DockProps) {
  const drag = useRef<{ y: number; height: number } | null>(null);

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "ArrowUp") onHeightChange(clampHeight(height + keyStep));
    else if (e.key === "ArrowDown") onHeightChange(clampHeight(height - keyStep));
    else return;
    e.preventDefault();
  };

  return (
    <section
      className={s.dock}
      aria-label={label}
      data-expanded={expanded ? "" : undefined}
      style={{ "--dock-height": `${String(height)}px` } as CSSProperties}
    >
      {expanded && (
        <div
          className={s.handle}
          role="separator"
          aria-orientation="horizontal"
          aria-label={resizeLabel}
          aria-valuenow={height}
          aria-valuemin={minHeight}
          tabIndex={0}
          onKeyDown={onKeyDown}
          onPointerDown={(e) => {
            e.currentTarget.setPointerCapture(e.pointerId);
            drag.current = { y: e.clientY, height };
          }}
          onPointerMove={(e) => {
            if (drag.current)
              onHeightChange(clampHeight(drag.current.height + drag.current.y - e.clientY));
          }}
          onPointerUp={() => {
            drag.current = null;
          }}
          onPointerCancel={() => {
            drag.current = null;
          }}
        />
      )}
      <div className={s.header}>
        <div className={s.tabs} role="tablist" aria-label={label}>
          {tabs.map((tab) => (
            <div
              key={tab.key}
              className={s.tab}
              data-active={tab.key === activeKey ? "" : undefined}
            >
              <button
                type="button"
                role="tab"
                id={`dock-tab-${tab.key}`}
                aria-selected={tab.key === activeKey}
                aria-controls={`dock-panel-${tab.key}`}
                className={s.tabButton}
                onClick={() => {
                  onSelect(tab.key);
                  if (!expanded) onExpandedChange(true);
                }}
              >
                <span className={s.tabLabel}>{tab.label}</span>
                {tab.status}
              </button>
              <button
                type="button"
                className={s.iconButton}
                aria-label={closeLabel(tab)}
                title={closeLabel(tab)}
                onClick={() => {
                  onClose(tab.key);
                }}
              >
                <CloseIcon size="sm" />
              </button>
            </div>
          ))}
        </div>
        <button
          type="button"
          className={s.iconButton}
          aria-label={expanded ? collapseLabel : expandLabel}
          aria-expanded={expanded}
          title={expanded ? collapseLabel : expandLabel}
          onClick={() => {
            onExpandedChange(!expanded);
          }}
        >
          {expanded ? <CollapseIcon size="sm" /> : <ExpandIcon size="sm" />}
        </button>
      </div>
      <div className={s.body} hidden={!expanded}>
        {tabs.length === 0 ? <div className={s.empty}>{empty}</div> : children}
      </div>
    </section>
  );
}

export interface DockPanelProps {
  /** The key of its tab. */
  tabKey: string;
  active: boolean;
  children: ReactNode;
}

/** A tab's content in a Dock. */
export function DockPanel({ tabKey, active, children }: DockPanelProps) {
  return (
    <div
      className={s.panel}
      role="tabpanel"
      id={`dock-panel-${tabKey}`}
      aria-labelledby={`dock-tab-${tabKey}`}
      hidden={!active}
    >
      {children}
    </div>
  );
}
