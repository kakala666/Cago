// The sections of a Machine's settings form, in page order. A new section
// is a component in this directory and an entry here; its fields are added
// to MachineSettings in internal/ui, named as in machine.yaml.
import { isWithin } from "../../../lib/fieldPath";
import { general } from "./General";
import { lifecycle } from "./Lifecycle";
import { resources } from "./Resources";
import type { MachineEditSection } from "./types";

export const editSections: readonly MachineEditSection[] = [general, resources, lifecycle];

/** The section that edits the field at path (a form path), if one does. */
export function sectionOf(
  path: string,
  sections: readonly MachineEditSection[] = editSections,
): MachineEditSection | undefined {
  return sections.find((s) => s.fields.some((f) => isWithin(path, f)));
}
