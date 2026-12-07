import type { ReactNode } from "react";
import s from "./Frame.module.css";

export interface AppFrameProps {
  nav: ReactNode;
  /** Above the content, across it: notices about the whole UI. */
  banner?: ReactNode;
  /** Below the content, across it: a Dock. */
  dock?: ReactNode;
  statusBar: ReactNode;
  children: ReactNode;
}

/** The window: navigation on the left, the content, a dock under it, the status bar below. */
export function AppFrame({ nav, banner, dock, statusBar, children }: AppFrameProps) {
  return (
    <div className={s.app}>
      <div className={s.nav}>{nav}</div>
      <div className={s.content}>
        {banner}
        <main className={s.main}>{children}</main>
        {dock}
      </div>
      <div className={s.statusBar}>{statusBar}</div>
    </div>
  );
}

export interface MasterDetailProps {
  list: ReactNode;
  detail: ReactNode;
}

/** A resource's page: its list beside the selected item's details. */
export function MasterDetail({ list, detail }: MasterDetailProps) {
  return (
    <div className={s.masterDetail}>
      <div className={s.master}>{list}</div>
      <div className={s.detail}>{detail}</div>
    </div>
  );
}

export interface StatusBarProps {
  start: ReactNode;
  end?: ReactNode;
}

/** The thin bar along the bottom of the window. */
export function StatusBar({ start, end }: StatusBarProps) {
  return (
    <footer className={s.bar}>
      <div className={s.barGroup}>{start}</div>
      <div className={s.barGroup}>{end}</div>
    </footer>
  );
}

/** A page without a list, as the settings: one column that scrolls. */
export function SinglePane({ children }: { children: ReactNode }) {
  return <div className={s.single}>{children}</div>;
}
