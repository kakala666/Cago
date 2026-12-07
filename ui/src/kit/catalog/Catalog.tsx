// The component catalog: every kit component in each of its states, on one
// page, to look at while working on the kit (`pnpm dev:fake`, then
// #/catalog). Development only; its sample texts are not UI texts.
import { useState, type ReactNode } from "react";
import { Button } from "../Button/Button";
import { DetailPage, DetailSection } from "../DetailPage/DetailPage";
import { TextAreaField } from "../Field/Field";
import { StatusBar } from "../Frame/Frame";
import { List, ListRow } from "../List/List";
import { ListPane } from "../ListPane/ListPane";
import { NavRail } from "../NavRail/NavRail";
import { Callout, Code, EmptyState } from "../Notice/Notice";
import { SearchField } from "../SearchField/SearchField";
import { Segmented } from "../Segmented/Segmented";
import { StatusBadge, type StatusTone } from "../StatusBadge/StatusBadge";
import {
  BusyIcon,
  DotIcon,
  ErrorIcon,
  FolderIcon,
  MachinesIcon,
  SearchIcon,
  SettingsIcon,
  WarningIcon,
} from "../icons";
import s from "./Catalog.module.css";

function Entry({ name, children }: { name: string; children: ReactNode }) {
  return (
    <section className={s.entry}>
      <h2 className={s.name}>{name}</h2>
      <div className={s.states}>{children}</div>
    </section>
  );
}

const tones: StatusTone[] = ["running", "busy", "error", "stopped"];
const rows = [
  {
    name: "work",
    tone: "running" as const,
    details: ["Client project", "Identity: work", "Ports: 3"],
  },
  { name: "oss", tone: "stopped" as const, details: ["Open source"] },
  { name: "a-machine-with-a-rather-long-name", tone: "error" as const, details: [] },
];

export function Catalog() {
  const [query, setQuery] = useState("");
  const [text, setText] = useState("");
  const [filter, setFilter] = useState<"all" | "running" | "notRunning">("all");
  const [selected, setSelected] = useState<string | undefined>("work");
  return (
    <div className={s.catalog}>
      <h1 className={s.title}>Cago kit</h1>

      <Entry name="Button">
        <Button>Default</Button>
        <Button variant="primary">Primary</Button>
        <Button variant="quiet">Quiet</Button>
        <Button icon={<SearchIcon size="sm" />}>With icon</Button>
        <Button disabled>Disabled</Button>
        <Button variant="primary" disabled>
          Primary disabled
        </Button>
      </Entry>

      <Entry name="StatusBadge">
        {tones.map((tone) => (
          <StatusBadge key={tone} tone={tone} label={tone} />
        ))}
      </Entry>

      <Entry name="Icons">
        <MachinesIcon label="machines" />
        <SearchIcon label="search" />
        <DotIcon label="dot" />
        <DotIcon label="filled dot" filled />
        <BusyIcon label="busy" />
        <ErrorIcon label="error" />
        <WarningIcon label="warning" />
        <SettingsIcon label="settings" />
        <FolderIcon label="folder" />
        <SearchIcon size="sm" label="small" />
      </Entry>

      <Entry name="SearchField">
        <SearchField label="Search" placeholder="Placeholder" value={query} onChange={setQuery} />
      </Entry>

      <Entry name="Segmented">
        <Segmented
          label="Filter"
          value={filter}
          onChange={setFilter}
          options={[
            { value: "all", label: "All" },
            { value: "running", label: "Running" },
            { value: "notRunning", label: "Not running" },
          ]}
        />
      </Entry>

      <Entry name="NavRail">
        <div className={s.frame}>
          <NavRail
            label="Navigation"
            items={[
              { key: "a", label: "Active", icon: MachinesIcon, href: "#/catalog", active: true },
              { key: "b", label: "Other", icon: SearchIcon, href: "#/catalog", active: false },
            ]}
          />
        </div>
      </Entry>

      <Entry name="ListPane, List, ListRow (selected, unselected, long name; arrow keys)">
        <div className={s.frame}>
          <ListPane
            title="Machines"
            count={rows.length}
            toolbar={<SearchField label="Search" value="" onChange={() => undefined} />}
          >
            <List
              label="List"
              items={rows}
              getKey={(r) => r.name}
              selectedKey={selected}
              onSelect={setSelected}
              renderRow={(r) => (
                <ListRow
                  title={r.name}
                  aside={<StatusBadge tone={r.tone} label={r.tone} />}
                  details={r.details}
                />
              )}
            />
          </ListPane>
        </div>
        <div className={s.frame}>
          <ListPane title="Empty" count={0}>
            <EmptyState title="Nothing here yet">
              <p>Some help, then a command:</p>
              <Code>cago create work</Code>
            </EmptyState>
          </ListPane>
        </div>
      </Entry>

      <Entry name="DetailPage">
        <div className={s.wide}>
          <DetailPage
            title="work"
            subtitle="Client project"
            aside={<StatusBadge tone="running" label="running" />}
          >
            <p>Section text in the reading face.</p>
          </DetailPage>
        </div>
        <div className={s.wide}>
          <DetailPage title="Settings">
            <DetailSection
              title="A section"
              aside={<Button icon={<FolderIcon size="sm" />}>Action…</Button>}
            >
              <p>What the section is about.</p>
            </DetailSection>
          </DetailPage>
        </div>
      </Entry>

      <Entry name="TextAreaField (plain, invalid, disabled)">
        <div className={s.wide}>
          <TextAreaField
            label="Lines"
            description="One per line."
            placeholder="https://mirror.example/cago/"
            value={text}
            onChange={setText}
          />
        </div>
        <div className={s.wide}>
          <TextAreaField
            label="Invalid"
            value="ftp://bad.example/"
            onChange={() => undefined}
            error="What is wrong with it."
          />
        </div>
        <div className={s.wide}>
          <TextAreaField label="Disabled" value="saving…" onChange={() => undefined} disabled />
        </div>
      </Entry>

      <Entry name="Callout">
        <div className={s.wide}>
          <Callout tone="warning" title="A warning">
            Something to know, with a path: <Code>C:\Users\me\.cago\cagod.pid</Code>
          </Callout>
        </div>
        <div className={s.wide}>
          <Callout tone="error" title="An error">
            What went wrong and where to look.
          </Callout>
        </div>
      </Entry>

      <Entry name="StatusBar">
        <div className={s.wide}>
          <StatusBar
            start={
              <>
                <StatusBadge tone="running" label="cagod running" />
                <span>Machines: 3, running: 1</span>
              </>
            }
            end={<span>Version 0.1.0</span>}
          />
        </div>
      </Entry>
    </div>
  );
}
