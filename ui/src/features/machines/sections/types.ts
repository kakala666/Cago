import type { ParseKeys } from "i18next";
import type { ComponentType } from "react";
import type { MachineDetail, MachineRow } from "../../../lib/api";

/** What every section of a Machine's details is given. */
export interface SectionProps {
  /** The Machine's row: its state, progress and failure, kept live by events. */
  machine: MachineRow;
  /** Its details: configuration, ports and syncs, kept live by events. */
  detail: MachineDetail;
}

/** A section of a Machine's details, as the registry lists it. */
export interface MachineSection {
  /** Stable: the section index and links to the section use it. */
  id: string;
  /** The text key of its title, in the page and in the index. */
  title: ParseKeys;
  /** Its content; the page puts it under its title. */
  Component: ComponentType<SectionProps>;
  /** Beside its title, if given: the section's own action, such as adding to it. */
  Aside?: ComponentType<SectionProps>;
  /** Whether it shows for this Machine; always, if not given. */
  shown?: (props: SectionProps) => boolean;
}
