import { Input } from "@base-ui/react/input";
import { SearchIcon } from "../icons";
import s from "./SearchField.module.css";

export interface SearchFieldProps {
  /** Names the field for screen readers. */
  label: string;
  placeholder?: string;
  value: string;
  onChange: (value: string) => void;
}

export function SearchField({ label, placeholder, value, onChange }: SearchFieldProps) {
  return (
    <div className={s.field}>
      <SearchIcon size="sm" />
      <Input
        type="search"
        className={s.input}
        aria-label={label}
        placeholder={placeholder}
        value={value}
        onValueChange={onChange}
      />
    </div>
  );
}
