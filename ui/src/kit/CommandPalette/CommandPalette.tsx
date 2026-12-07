import { Autocomplete } from "@base-ui/react/autocomplete";
import { Dialog } from "@base-ui/react/dialog";
import { SearchIcon } from "../icons";
import s from "./CommandPalette.module.css";

export interface PaletteItem {
  /** Unique among all the palette's items; what onChoose receives. */
  key: string;
  label: string;
  /** Beside the label, quieter; searched as well. */
  detail?: string;
  /** What kind of thing it is, at the row's end. */
  kind: string;
}

export interface PaletteGroup {
  key: string;
  label: string;
  items: readonly PaletteItem[];
}

export interface CommandPaletteProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Names the palette and its field. */
  label: string;
  placeholder: string;
  /** Shown when nothing matches what is typed. */
  empty: string;
  groups: readonly PaletteGroup[];
  /** An item was chosen, by click or Enter; the palette closes. */
  onChoose: (key: string) => void;
}

interface Group {
  value: string;
  label: string;
  items: PaletteItem[];
}

function matches(item: PaletteItem, query: string): boolean {
  const q = query.trim().toLowerCase();
  if (q === "") return true;
  return item.label.toLowerCase().includes(q) || (item.detail?.toLowerCase().includes(q) ?? false);
}

/**
 * A search over the page: type to narrow the items, move with the up and
 * down arrow keys, Enter goes to the highlighted one, Escape closes.
 */
export function CommandPalette({
  open,
  onOpenChange,
  label,
  placeholder,
  empty,
  groups,
  onChoose,
}: CommandPaletteProps) {
  const items: Group[] = groups
    .filter((g) => g.items.length > 0)
    .map((g) => ({ value: g.key, label: g.label, items: [...g.items] }));

  const choose = (key: string) => {
    onOpenChange(false);
    onChoose(key);
  };

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Backdrop className={s.backdrop} />
        <Dialog.Viewport className={s.viewport}>
          <Dialog.Popup className={s.popup} aria-label={label}>
            <Autocomplete.Root
              open
              inline
              items={items}
              filter={matches}
              itemToStringValue={(item: PaletteItem) => item.label}
              autoHighlight="always"
              keepHighlight
            >
              <div className={s.field}>
                <SearchIcon size="sm" />
                <Autocomplete.Input
                  className={s.input}
                  aria-label={label}
                  placeholder={placeholder}
                />
              </div>
              <div className={s.results}>
                <Autocomplete.Empty className={s.empty}>{empty}</Autocomplete.Empty>
                <Autocomplete.List className={s.list}>
                  {(group: Group) => (
                    <Autocomplete.Group key={group.value} items={group.items} className={s.group}>
                      <Autocomplete.GroupLabel className={s.groupLabel}>
                        {group.label}
                      </Autocomplete.GroupLabel>
                      <Autocomplete.Collection>
                        {(item: PaletteItem) => (
                          <Autocomplete.Item
                            key={item.key}
                            value={item}
                            className={s.item}
                            onClick={() => {
                              choose(item.key);
                            }}
                          >
                            <span className={s.label}>{item.label}</span>
                            {item.detail && <span className={s.detail}>{item.detail}</span>}
                            <span className={s.kind}>{item.kind}</span>
                          </Autocomplete.Item>
                        )}
                      </Autocomplete.Collection>
                    </Autocomplete.Group>
                  )}
                </Autocomplete.List>
              </div>
            </Autocomplete.Root>
          </Dialog.Popup>
        </Dialog.Viewport>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
