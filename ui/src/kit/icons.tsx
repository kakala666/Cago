// The UI's icons: Lucide, with a 1.5px stroke at every size. Features and the
// app use these, never lucide-react itself.
import {
  ChevronDown,
  ChevronUp,
  Check,
  Circle,
  Copy,
  ExternalLink,
  Play,
  RotateCw,
  Square,
  SquareTerminal,
  X,
  CircleAlert,
  FolderOpen,
  IdCard,
  LayoutTemplate,
  Package,
  Plus,
  Trash2,
  LoaderCircle,
  Monitor,
  Pencil,
  Search,
  Settings,
  ShieldCheck,
  TriangleAlert,
  type LucideIcon,
} from "lucide-react";
import { cx } from "./cx";
import s from "./icons.module.css";

export interface IconProps {
  size?: "sm" | "md";
  /** A label makes the icon meaningful to screen readers; otherwise it is decoration. */
  label?: string;
  /** Fills the shape with the current colour, as for a solid status dot. */
  filled?: boolean;
}

export type Icon = (props: IconProps) => React.JSX.Element;

function preset(C: LucideIcon): Icon {
  return function PresetIcon({ size = "md", label, filled = false }: IconProps) {
    return (
      <C
        className={cx(s.icon, s[size], filled && s.filled)}
        strokeWidth={1.5}
        nonScalingStroke
        aria-hidden={label === undefined}
        aria-label={label}
        role={label === undefined ? undefined : "img"}
      />
    );
  };
}

export const MachinesIcon = preset(Monitor);
export const SearchIcon = preset(Search);
export const DotIcon = preset(Circle);
export const BusyIcon = preset(LoaderCircle);
export const ErrorIcon = preset(TriangleAlert);
export const WarningIcon = preset(CircleAlert);
export const StartIcon = preset(Play);
export const StopIcon = preset(Square);
export const RetryIcon = preset(RotateCw);
export const SettingsIcon = preset(Settings);
export const FolderIcon = preset(FolderOpen);
export const TerminalIcon = preset(SquareTerminal);
export const CloseIcon = preset(X);
export const CollapseIcon = preset(ChevronDown);
export const ExpandIcon = preset(ChevronUp);
export const HostCheckIcon = preset(ShieldCheck);
export const CopyIcon = preset(Copy);
export const DoneIcon = preset(Check);
export const OpenExternalIcon = preset(ExternalLink);
export const EditIcon = preset(Pencil);
export const IdentitiesIcon = preset(IdCard);
export const TemplatesIcon = preset(LayoutTemplate);
export const ToolsIcon = preset(Package);
export const AddIcon = preset(Plus);
export const DeleteIcon = preset(Trash2);
