// Editing a Machine's settings: the editor, and the registry of its form's
// sections (registry.ts). The new-machine wizard reuses some sections.
export { editSections, sectionOf } from "./registry";
export { MachineEditor, type EditStart, type MachineEditorProps } from "./MachineEditor";
export { IdentityField } from "./General";
export { mounts as mountsSection } from "./Mounts";
export { resources as resourcesSection } from "./Resources";
export { tools as toolsSection } from "./Tools";
export type { EditSectionProps, MachineEditSection } from "./types";
