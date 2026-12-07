import { Tabs as BaseTabs } from "@base-ui/react/tabs";
import type { ReactNode } from "react";
import s from "./Tabs.module.css";

export interface Tab<V extends string> {
  value: V;
  label: string;
  /** Shown while its tab is chosen. */
  content: ReactNode;
}

export interface TabsProps<V extends string> {
  /** Names the row of tabs for screen readers. */
  label: string;
  tabs: readonly Tab<V>[];
  value: V;
  /**
   * The user asks for another tab. The tab changes once value does, so the
   * owner can refuse, or first do what changing needs.
   */
  onChange: (value: V) => void;
  /** Next to the tabs, at the end of their row. */
  aside?: ReactNode;
}

/** Views of one thing, one shown at a time, chosen by a row of tabs. */
export function Tabs<V extends string>({ label, tabs, value, onChange, aside }: TabsProps<V>) {
  return (
    <BaseTabs.Root
      className={s.root}
      value={value}
      onValueChange={(next: unknown) => {
        const tab = tabs.find((t) => t.value === next);
        if (tab && tab.value !== value) onChange(tab.value);
      }}
    >
      <div className={s.bar}>
        <BaseTabs.List className={s.list} aria-label={label}>
          {tabs.map((t) => (
            <BaseTabs.Tab key={t.value} value={t.value} className={s.tab}>
              {t.label}
            </BaseTabs.Tab>
          ))}
        </BaseTabs.List>
        {aside}
      </div>
      {tabs.map((t) => (
        <BaseTabs.Panel key={t.value} value={t.value} className={s.panel}>
          {t.content}
        </BaseTabs.Panel>
      ))}
    </BaseTabs.Root>
  );
}
