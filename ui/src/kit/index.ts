// Cago's component library: the only place that decides how the UI looks
// (docs/ARCHITECTURE.md §10). It knows nothing of Cago's business: features
// map their states and texts onto these components.
export { Button, IconButton, type ButtonProps, type IconButtonProps } from "./Button/Button";
export { StatusBadge, type StatusBadgeProps, type StatusTone } from "./StatusBadge/StatusBadge";
export { NavRail, type NavRailItem, type NavRailMark, type NavRailProps } from "./NavRail/NavRail";
export { List, ListRow, type ListProps, type ListRowProps } from "./List/List";
export { ListPane, type ListPaneProps } from "./ListPane/ListPane";
export { SearchField, type SearchFieldProps } from "./SearchField/SearchField";
export { Segmented, type SegmentedOption, type SegmentedProps } from "./Segmented/Segmented";
export {
  Callout,
  Code,
  CodeBlock,
  EmptyState,
  Note,
  type CalloutProps,
  type NoteProps,
} from "./Notice/Notice";
export { CommandList, type Command, type CommandListProps } from "./CommandList/CommandList";
export { AppFrame, MasterDetail, SinglePane, StatusBar } from "./Frame/Frame";
export {
  DetailPage,
  DetailSection,
  type DetailIndexEntry,
  type DetailPageProps,
  type DetailSectionProps,
} from "./DetailPage/DetailPage";
export { Facts, type Fact, type FactsProps } from "./Facts/Facts";
export { Meter, type MeterProps } from "./Meter/Meter";
export { CellGroup, CellStack, Table, type TableColumn, type TableProps } from "./Table/Table";
export { Tag, type TagProps } from "./Tag/Tag";
export {
  FieldGroup,
  FieldHint,
  type FieldGroupProps,
  type FieldHintProps,
  SelectField,
  SwitchField,
  TextAreaField,
  TextField,
  type SelectFieldProps,
  type SelectOption,
  type SwitchFieldProps,
  type TextAreaFieldProps,
  type TextFieldProps,
} from "./Field/Field";
export { ChoiceList, type Choice, type ChoiceListProps } from "./ChoiceList/ChoiceList";
export {
  ConfirmDialog,
  Dialog,
  InfoDialog,
  type ConfirmDialogProps,
  type DialogProps,
  type InfoDialogProps,
} from "./Dialog/Dialog";
export {
  CommandPalette,
  type CommandPaletteProps,
  type PaletteGroup,
  type PaletteItem,
} from "./CommandPalette/CommandPalette";
export {
  Keys,
  ShortcutHint,
  ShortcutTable,
  type KeysProps,
  type ShortcutHintProps,
  type ShortcutTableProps,
} from "./Keys/Keys";
export { Dock, DockPanel, type DockPanelProps, type DockProps, type DockTab } from "./Dock/Dock";
export { Terminal, type TerminalProps, type TerminalScreen } from "./Terminal/Terminal";
export * from "./icons";
export { Tabs, type Tab, type TabsProps } from "./Tabs/Tabs";
export { ToastProvider, useToast, type ToastMessage } from "./Toast/Toast";
export { EditBar, type EditBarProps } from "./EditBar/EditBar";
export { YamlEditor, type YamlEditorProps } from "./YamlEditor/YamlEditor";
