// The sections of a Machine's details, in page order. A new section is a
// component in this directory and an entry here; the page and its section
// index follow from this list.
import { mounts } from "./Mounts";
import { overview } from "./Overview";
import { ports } from "./Ports";
import { snapshots } from "./Snapshots";
import type { MachineSection, SectionProps } from "./types";

export const sections: readonly MachineSection[] = [overview, ports, mounts, snapshots];

/** The sections that show for this Machine, in page order. */
export function shownSections(props: SectionProps): MachineSection[] {
  return sections.filter((s) => s.shown?.(props) ?? true);
}

export type { MachineSection, SectionProps } from "./types";
