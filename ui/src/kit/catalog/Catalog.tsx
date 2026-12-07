// The component catalog: every kit component in each of its states, on one
// page, to look at while working on the kit (`pnpm dev:fake`, then
// #/catalog). Development only; its sample texts are not UI texts.
import { useState, type ReactNode } from "react";
import { Button, IconButton } from "../Button/Button";
import { Facts } from "../Facts/Facts";
import { Meter } from "../Meter/Meter";
import { CellGroup, CellStack, Table } from "../Table/Table";
import { Tag } from "../Tag/Tag";
import { DetailPage, DetailSection } from "../DetailPage/DetailPage";
import {
  FieldGroup,
  FieldHint,
  SelectField,
  SwitchField,
  TextAreaField,
  TextField,
} from "../Field/Field";
import { ConfirmDialog, Dialog, InfoDialog } from "../Dialog/Dialog";
import { CommandPalette } from "../CommandPalette/CommandPalette";
import { Keys, ShortcutHint, ShortcutTable } from "../Keys/Keys";
import { EditBar } from "../EditBar/EditBar";
import { Tabs } from "../Tabs/Tabs";
import { YamlEditor } from "../YamlEditor/YamlEditor";
import { StatusBar } from "../Frame/Frame";
import { List, ListRow } from "../List/List";
import { ListPane } from "../ListPane/ListPane";
import { NavRail } from "../NavRail/NavRail";
import { Callout, Code, CodeBlock, EmptyState, Note } from "../Notice/Notice";
import { CommandList } from "../CommandList/CommandList";
import { SearchField } from "../SearchField/SearchField";
import { ChoiceList } from "../ChoiceList/ChoiceList";
import { Segmented } from "../Segmented/Segmented";
import { StatusBadge, type StatusTone } from "../StatusBadge/StatusBadge";
import {
  BusyIcon,
  CopyIcon,
  DotIcon,
  OpenExternalIcon,
  ErrorIcon,
  MachinesIcon,
  RetryIcon,
  SearchIcon,
  StartIcon,
  StopIcon,
  FolderIcon,
  SettingsIcon,
  HostCheckIcon,
  WarningIcon,
  TerminalIcon,
  CloseIcon,
  CollapseIcon,
  ExpandIcon,
  IdentitiesIcon,
  AddIcon,
  DeleteIcon,
} from "../icons";
import { Dock, DockPanel } from "../Dock/Dock";
import { Terminal } from "../Terminal/Terminal";
import s from "./Catalog.module.css";

function Entry({ name, children }: { name: string; children: ReactNode }) {
  return (
    <section className={s.entry}>
      <h2 className={s.name}>{name}</h2>
      <div className={s.states}>{children}</div>
    </section>
  );
}

const tones: StatusTone[] = ["running", "busy", "warning", "error", "stopped"];
const rows = [
  {
    name: "work",
    tone: "running" as const,
    details: ["Client project", "Identity: work", "Ports: 3"],
  },
  { name: "oss", tone: "stopped" as const, details: ["Open source"] },
  { name: "starting", tone: "busy" as const, details: [], note: "busy" as const },
  {
    name: "a-machine-with-a-rather-long-name",
    tone: "error" as const,
    details: [],
    note: "error" as const,
  },
];

export function Catalog() {
  const [query, setQuery] = useState("");
  const [text, setText] = useState("");
  const [line, setLine] = useState("");
  const [dialog, setDialog] = useState<
    "form" | "confirm" | "failed" | "info" | "palette" | undefined
  >(undefined);
  const [filter, setFilter] = useState<"all" | "running" | "notRunning">("all");
  const [selected, setSelected] = useState<string | undefined>("work");
  const [on, setOn] = useState(true);
  const [choice, setChoice] = useState("personal");
  const [template, setTemplate] = useState("");
  const [tab, setTab] = useState<"form" | "yaml">("form");
  const [yamlText, setYamlText] = useState("apiVersion: cago/v1\nkind: Machine\nname: work\n");
  return (
    <div className={s.catalog}>
      <h1 className={s.title}>Cago kit</h1>

      <Entry name="Button">
        <Button>Default</Button>
        <Button variant="primary">Primary</Button>
        <Button variant="quiet">Quiet</Button>
        <Button variant="danger">Danger</Button>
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
        <StartIcon label="start" />
        <StopIcon label="stop" />
        <RetryIcon label="retry" />
        <SettingsIcon label="settings" />
        <FolderIcon label="folder" />
        <CopyIcon label="copy" />
        <OpenExternalIcon label="open externally" />
        <TerminalIcon label="terminal" />
        <IdentitiesIcon label="identities" />
        <AddIcon label="add" />
        <DeleteIcon label="delete" />
        <CloseIcon label="close" />
        <CollapseIcon label="collapse" />
        <ExpandIcon label="expand" />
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

      <Entry name="ChoiceList (with a tag)">
        <ChoiceList
          label="Template"
          value={template}
          onChange={setTemplate}
          choices={[
            { value: "", title: "Blank", description: "The defaults." },
            {
              value: "claude-code-dev",
              title: "claude-code-dev",
              description: "Claude Code development",
              aside: <Tag>Built-in</Tag>,
            },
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
              {
                key: "c",
                label: "Quiet mark",
                icon: HostCheckIcon,
                href: "#/catalog",
                active: false,
                mark: { tone: "quiet", label: "All is well" },
              },
              {
                key: "d",
                label: "Warning",
                icon: HostCheckIcon,
                href: "#/catalog",
                active: false,
                mark: { tone: "warning", label: "2 warnings", count: 2 },
              },
              {
                key: "e",
                label: "Error",
                icon: HostCheckIcon,
                href: "#/catalog",
                active: false,
                mark: { tone: "error", label: "12 problems", count: 12 },
              },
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
                  footer={
                    r.note === "busy" ? (
                      <Note tone="busy">Downloading the image: 512.0 MiB / 1.0 GiB (50%)</Note>
                    ) : r.note === "error" ? (
                      <Note
                        tone="error"
                        title="Start failed while booting"
                        action={
                          <Button variant="quiet" icon={<RetryIcon size="sm" />}>
                            Retry
                          </Button>
                        }
                      >
                        Error: QEMU exited with status 1
                      </Note>
                    ) : undefined
                  }
                  actions={
                    r.tone === "running" ? (
                      <Button variant="quiet" icon={<StopIcon size="sm" />}>
                        Stop
                      </Button>
                    ) : (
                      <Button
                        variant="quiet"
                        icon={<StartIcon size="sm" />}
                        disabled={r.tone === "busy"}
                      >
                        Start
                      </Button>
                    )
                  }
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
        <div className={s.scroll}>
          <DetailPage
            title="work"
            subtitle="With a section index, meta and actions; scroll it"
            aside={<StatusBadge tone="running" label="running" />}
            meta="Up 2 h 5 min"
            actions={
              <Button variant="quiet" icon={<StopIcon size="sm" />}>
                Stop
              </Button>
            }
            index={[
              { id: "one", label: "One" },
              { id: "two", label: "Two" },
              { id: "three", label: "Three" },
            ]}
            indexLabel="Sections"
          >
            {["one", "two", "three"].map((id) => (
              <DetailSection key={id} id={id} title={id}>
                <p>Section {id}.</p>
                <p>More text, to have something to scroll.</p>
                <p>And more.</p>
              </DetailSection>
            ))}
          </DetailPage>
        </div>
      </Entry>

      <Entry name="Facts">
        <div className={s.wide}>
          <Facts
            items={[
              { label: "Resources", value: "4 CPUs, 8GiB of memory" },
              { label: "A long one", value: "http://alice@proxy.example:3128/a/rather/long/path" },
            ]}
          />
        </div>
      </Entry>

      <Entry name="Meter">
        <div className={s.wide}>
          <Meter label="Disk" value={12} max={100} valueText="12 GiB of 100 GiB" />
          <Meter label="Disk, over" value={112} max={100} valueText="112 GiB of 100 GiB" />
        </div>
      </Entry>

      <Entry name="Table, Tag, IconButton">
        <div className={s.wide}>
          <Table
            label="Ports"
            rows={[
              { port: 3000, host: "127.0.0.1:3001", tags: ["warning", "neutral"] as const },
              { port: 5432, host: "0.0.0.0:15432", tags: ["accent"] as const },
            ]}
            getKey={(r) => String(r.port)}
            columns={[
              { key: "port", header: "Port", mono: true, cell: (r) => r.port },
              {
                key: "host",
                header: "Host",
                grow: true,
                cell: (r) => (
                  <CellStack>
                    <CellGroup>
                      <Code>{r.host}</Code>
                      <IconButton label="Copy" icon={<CopyIcon size="sm" />} />
                      <IconButton label="Open" icon={<OpenExternalIcon size="sm" />} />
                      {r.tags.map((tone) => (
                        <Tag key={tone} tone={tone}>
                          {tone}
                        </Tag>
                      ))}
                    </CellGroup>
                    <span>A line under it.</span>
                  </CellStack>
                ),
              },
            ]}
          />
        </div>
        <IconButton label="Disabled" icon={<CopyIcon size="sm" />} disabled />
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

      <Entry name="TextField (plain, mono, secret, invalid, disabled, action, suggestions)">
        <TextField label="Name" description="What to call it." value={line} onChange={setLine} />
        <TextField label="Mono" value="before-upgrade" onChange={() => undefined} mono />
        <TextField label="Secret" value="s3cret" onChange={() => undefined} secret />
        <TextField
          label="Invalid"
          value="not ok"
          onChange={() => undefined}
          error="What is wrong with it."
        />
        <TextField label="Disabled" value="saving…" onChange={() => undefined} disabled />
        <TextField
          label="With an action and suggestions"
          value="D:/code"
          onChange={() => undefined}
          mono
          suggestions={[{ value: "D:/code/app", label: "app" }]}
          action={<Button>Browse…</Button>}
        />
      </Entry>

      <Entry name="FieldGroup, FieldHint (legend, divided)">
        <FieldGroup label="Default tools" legend>
          <FieldHint>A line of explanation, not tied to one field.</FieldHint>
        </FieldGroup>
        <FieldGroup label="Item 1" divided>
          <TextField label="Path" value="/work/app" onChange={() => undefined} mono />
        </FieldGroup>
      </Entry>

      <Entry name="CodeBlock">
        <CodeBlock label="Script">{"apt-get update\napt-get install -y jq"}</CodeBlock>
      </Entry>

      <Entry name="Dialog, ConfirmDialog (click to open)">
        <Button
          onClick={() => {
            setDialog("form");
          }}
        >
          Form dialog
        </Button>
        <Button
          onClick={() => {
            setDialog("confirm");
          }}
        >
          Confirm dialog
        </Button>
        <Button
          onClick={() => {
            setDialog("failed");
          }}
        >
          Confirm dialog, failed
        </Button>
        <Dialog
          open={dialog === "form"}
          onOpenChange={() => {
            setDialog(undefined);
          }}
          title="Name it"
          description="What the form is for."
          submitLabel="Create"
          cancelLabel="Cancel"
          onSubmit={() => {
            setDialog(undefined);
          }}
        >
          <TextField label="Name" value={line} onChange={setLine} mono />
        </Dialog>
        <ConfirmDialog
          open={dialog === "confirm" || dialog === "failed"}
          onOpenChange={() => {
            setDialog(undefined);
          }}
          title="Discard it?"
          confirmLabel="Discard"
          cancelLabel="Cancel"
          error={dialog === "failed" ? "Why it failed." : undefined}
          onConfirm={() => {
            setDialog(undefined);
          }}
        >
          <p>What is lost, and what is kept.</p>
        </ConfirmDialog>
      </Entry>

      <Entry name="InfoDialog, CommandPalette (click to open)">
        <Button
          onClick={() => {
            setDialog("info");
          }}
        >
          Info dialog
        </Button>
        <Button
          onClick={() => {
            setDialog("palette");
          }}
        >
          Command palette
        </Button>
        <InfoDialog
          open={dialog === "info"}
          onOpenChange={() => {
            setDialog(undefined);
          }}
          title="Keyboard shortcuts"
          closeLabel="Close"
        >
          <ShortcutTable
            label="Keyboard shortcuts"
            rows={[
              { key: "search", chords: ["Ctrl+K"], label: "Search" },
              { key: "move", chords: ["↑", "↓"], label: "Choose in a list" },
            ]}
          />
        </InfoDialog>
        <CommandPalette
          open={dialog === "palette"}
          onOpenChange={() => {
            setDialog(undefined);
          }}
          label="Search"
          placeholder="Go to…"
          empty="Nothing matches."
          groups={[
            {
              key: "pages",
              label: "Pages",
              items: [{ key: "machines", label: "Machines", kind: "Page" }],
            },
            {
              key: "machines",
              label: "Machines",
              items: [
                { key: "work", label: "work", detail: "Work", kind: "Machine" },
                { key: "play", label: "play", kind: "Machine" },
              ],
            },
          ]}
          onChoose={() => undefined}
        />
      </Entry>

      <Entry name="Keys, ShortcutHint">
        <Keys chords={["Ctrl+K"]} />
        <Keys chords={["Home", "End"]} />
        <ShortcutHint chords={["Ctrl+/"]} label="Shortcuts" onClick={() => undefined} />
      </Entry>

      <Entry name="TextField, SelectField, SwitchField (plain, invalid)">
        <TextField
          label="Memory"
          description="For example 8GiB."
          mono
          value={text}
          onChange={setText}
        />
        <TextField
          label="Invalid"
          mono
          value="lots"
          onChange={() => undefined}
          error="Not a size."
        />
        <SelectField
          label="Identity"
          options={[
            { value: "", label: "None" },
            { value: "personal", label: "personal" },
            { value: "work", label: "work" },
          ]}
          value={choice}
          onChange={setChoice}
        />
        <SwitchField
          label="Start with Cago"
          description="A setting."
          checked={on}
          onChange={setOn}
        />
      </Entry>

      <Entry name="Tabs, YamlEditor (with an error on line 3), EditBar">
        <div className={s.wide}>
          <Tabs
            label="Edit as"
            value={tab}
            onChange={setTab}
            tabs={[
              { value: "form", label: "Form", content: <p>The form.</p> },
              {
                value: "yaml",
                label: "YAML",
                content: (
                  <YamlEditor
                    label="machine.yaml"
                    value={yamlText}
                    onChange={setYamlText}
                    error={{ message: "Not a valid name.", line: 3 }}
                    lineLabel={(n) => `Line ${String(n)}`}
                  />
                ),
              },
            ]}
          />
          <EditBar label="Edit actions" status="Unsaved changes">
            <Button
              onClick={() => {
                setDialog("confirm");
              }}
            >
              Cancel
            </Button>
            <Button variant="primary">Save</Button>
          </EditBar>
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
        <div className={s.wide}>
          <Callout tone="warning" title="With an action" action={<Button>Go there</Button>}>
            Something to look at elsewhere.
          </Callout>
        </div>
      </Entry>

      <Entry name="CommandList (click Copy)">
        <div className={s.wide}>
          <CommandList
            label="Commands"
            commands={[
              { label: "Debian, Ubuntu", command: "sudo apt install qemu-system-x86" },
              { label: "Fedora", command: "sudo dnf install qemu-kvm" },
              {
                label: "",
                command:
                  "a command without a label, long enough to wrap onto another line when the pane is narrow",
              },
            ]}
            copyLabel="Copy"
            copiedLabel="Copied"
            onCopy={() => Promise.resolve()}
          />
        </div>
      </Entry>

      <Entry name="Note">
        <div className={s.wide}>
          <Note tone="busy">Booting</Note>
        </div>
        <div className={s.wide}>
          <Note tone="error" title="Stop failed">
            Error: the machine did not stop in time
          </Note>
        </div>
      </Entry>

      <Entry name="Dock, Terminal (tabs with states; drag the top edge; collapse)">
        <div className={s.wide}>
          <CatalogDock />
        </div>
      </Entry>

      <Entry name="StatusBar">
        <div className={s.wide}>
          <StatusBar
            start={
              <>
                <StatusBadge tone="running" label="cagod connected" />
                <StatusBadge tone="busy" label="Reconnecting to cagod…" />
                <span>Machines: 3, running: 1</span>
                <StatusBadge tone="running" label="Host checks passed" href="#/catalog" />
                <StatusBadge
                  tone="warning"
                  label="Host checks: 1 need attention"
                  href="#/catalog"
                />
              </>
            }
            end={<span>Version 0.1.0</span>}
          />
        </div>
      </Entry>
    </div>
  );
}

function CatalogDock() {
  const [active, setActive] = useState("a");
  const [expanded, setExpanded] = useState(true);
  const [height, setHeight] = useState(160);
  const [tabs, setTabs] = useState([
    { key: "a", label: "work" },
    { key: "b", label: "oss", status: <StatusBadge tone="busy" label="Starting" /> },
    { key: "c", label: "spike", status: <StatusBadge tone="stopped" label="Ended" /> },
  ]);
  return (
    <Dock
      label="Terminals"
      tabs={tabs}
      activeKey={active}
      onSelect={setActive}
      onClose={(key) => {
        setTabs((ts) => ts.filter((t) => t.key !== key));
      }}
      closeLabel={(t) => `Close ${t.label}`}
      expanded={expanded}
      onExpandedChange={setExpanded}
      expandLabel="Show"
      collapseLabel="Hide"
      height={height}
      onHeightChange={setHeight}
      resizeLabel="Height"
      empty="No terminal is open."
    >
      {tabs.map((t) => (
        <DockPanel key={t.key} tabKey={t.key} active={t.key === active}>
          <Terminal
            label={t.label}
            active={expanded && t.key === active}
            onReady={(screen) => {
              screen.write(`[1m${t.label}[0m $ ls
README.md  src  [34mdocs[0m
$ `);
            }}
            onInput={() => {
              /* no shell behind it */
            }}
            onResize={() => {
              /* nothing to tell */
            }}
          />
        </DockPanel>
      ))}
    </Dock>
  );
}
