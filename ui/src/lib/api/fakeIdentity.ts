// identity.yaml for the fake Api: just enough of the format to edit an
// Identity as a form or as text, as internal/ui and cagod do. The form's
// fields (description, git, ssh, secrets) are read and written; every other
// top-level field is kept as it is written.
import { lineOf } from "./fakeConfig";
import { ApiError, type IdentityDetail, type IdentitySettings } from "./types";

/** An identity.yaml text, taken apart: the name, the form's part, the rest. */
interface Parsed {
  name: string;
  settings: IdentitySettings;
  rest: string[];
}

/** The settings of an Identity with these details. */
export function settingsOf(d: IdentityDetail): IdentitySettings {
  return {
    description: d.description ?? "",
    git: { ...d.git },
    ssh: { keys: d.ssh.keys.map((k) => k.replaceAll("\\", "/")), hostAgent: d.ssh.hostAgent },
    secrets: [...d.secrets],
  };
}

/** The configuration of an Identity with these details, as cagod would write it. */
export function identityConfigOf(d: IdentityDetail): string {
  const rest: string[] = [];
  if (d.env.length > 0) {
    rest.push("env:", ...d.env.map((e) => `  ${e.name}: ${JSON.stringify(e.value)}`));
  }
  if (d.mounts.length > 0) {
    rest.push("mounts:");
    for (const m of d.mounts) {
      rest.push(`  - host: ${m.host.replaceAll("\\", "/")}`, `    target: ${m.target}`);
      if (m.writable) rest.push("    writable: true");
      if (m.sync) rest.push("    sync: true");
    }
  }
  for (const [key, list] of [
    ["provisionScripts", d.provisionScripts],
    ["startupScripts", d.startupScripts],
  ] as const) {
    if (list.length === 0) continue;
    rest.push(`${key}:`);
    for (const s of list) {
      rest.push(`  - content: ${JSON.stringify(s.content)}`);
      if (s.asRoot) rest.push("    asRoot: true");
    }
  }
  return format(d.name, settingsOf(d), rest);
}

function format(name: string, s: IdentitySettings, rest: string[]): string {
  const lines = ["apiVersion: cago/v1", "kind: Identity", `name: ${name}`];
  if (s.description !== "") lines.push(`description: ${s.description}`);
  if (s.git.userName !== "" || s.git.email !== "") {
    lines.push("git:");
    if (s.git.userName !== "") lines.push(`  userName: ${s.git.userName}`);
    if (s.git.email !== "") lines.push(`  email: ${s.git.email}`);
  }
  if (s.ssh.keys.length > 0 || s.ssh.hostAgent) {
    lines.push("ssh:");
    if (s.ssh.keys.length > 0) lines.push("  keys:", ...s.ssh.keys.map((k) => `    - ${k}`));
    if (s.ssh.hostAgent) lines.push("  hostAgent: true");
  }
  lines.push(...rest);
  if (s.secrets.length > 0) lines.push(`secrets: [${s.secrets.join(", ")}]`);
  return lines.join("\n") + "\n";
}

function syntax(i: number, what: string): ApiError {
  return new ApiError(
    "config-syntax",
    `Invalid configuration: invalid configuration file: [${String(i + 1)}:1] ${what}`,
    undefined,
    i + 1,
  );
}

/** Takes a text apart, failing as cagod would on what is not valid. */
function parse(text: string): Parsed {
  const lines = text.split("\n");
  const top: [string, string][] = [];
  const blocks = new Map<string, string[]>();
  lines.forEach((line, i) => {
    if (line.trim() === "" || line.trimStart().startsWith("#")) return;
    if ((line.match(/\[/g) ?? []).length !== (line.match(/\]/g) ?? []).length) {
      throw syntax(i, "sequence end token ']' not found");
    }
    if (/^\s/.test(line)) {
      const last = top.at(-1);
      if (!last) throw syntax(i, "unexpected key name");
      blocks.get(last[0])?.push(line);
      return;
    }
    const m = /^([A-Za-z]+):\s*(.*)$/.exec(line);
    if (!m) throw syntax(i, "unexpected key name");
    top.push([m[1] ?? "", m[2] ?? ""]);
    blocks.set(m[1] ?? "", []);
  });
  const value = (key: string) => unquote(top.find(([k]) => k === key)?.[1] ?? "");
  const sub = (key: string, field: string) =>
    (blocks.get(key) ?? [])
      .map((l) => /^\s+(\w+):\s*(.*)$/.exec(l))
      .find((m) => m?.[1] === field)?.[2] ?? "";
  const keys = (blocks.get("ssh") ?? [])
    .map((l) => /^\s+-\s*(.+)$/.exec(l)?.[1]?.trim())
    .filter((k): k is string => k !== undefined);
  const secrets = value("secrets")
    .replace(/^\[|\]$/g, "")
    .split(",")
    .map((x) => x.trim())
    .filter((x) => x !== "");
  const settings: IdentitySettings = {
    description: value("description"),
    git: { userName: sub("git", "userName"), email: sub("git", "email") },
    ssh: { keys, hostAgent: sub("ssh", "hostAgent") === "true" },
    secrets,
  };
  check(settings, text);
  const own = new Set(["apiVersion", "kind", "name", "description", "git", "ssh", "secrets"]);
  const rest: string[] = [];
  for (const [k, v] of top) {
    if (own.has(k)) continue;
    rest.push(v === "" ? `${k}:` : `${k}: ${v}`, ...(blocks.get(k) ?? []));
  }
  return { name: value("name"), settings, rest };
}

/** Checks the form's fields as cagod would. */
function check(s: IdentitySettings, text?: string) {
  const at = (field: string) => (text === undefined ? undefined : lineOf(text, field));
  if (s.ssh.keys.length > 0 && s.ssh.hostAgent) {
    throw new ApiError(
      "ssh-exclusive",
      "Invalid configuration: ssh: use either keys or hostAgent, not both",
      "ssh",
      at("ssh"),
    );
  }
  s.ssh.keys.forEach((k, i) => {
    if (!/^([A-Za-z]:[\\/]|\/|~\/)/.test(k)) {
      const field = `ssh.keys[${String(i)}]`;
      throw new ApiError(
        "host-path/not-absolute",
        `Invalid configuration: ${field}: "${k}" is not an absolute path`,
        field,
        at(field),
      );
    }
  });
}

/** The form's part of a text. */
export function identityYamlToSettings(text: string): IdentitySettings {
  return parse(text).settings;
}

/** The text with the form's settings written in, the rest kept. */
export function identitySettingsToYaml(text: string, settings: IdentitySettings): string {
  const p = parse(text);
  check(settings);
  return format(p.name, settings, p.rest);
}

/** The name and settings of a text, failing as cagod would. */
export function parseIdentity(text: string): { name: string; settings: IdentitySettings } {
  const p = parse(text);
  return { name: p.name, settings: p.settings };
}

/** A scalar as YAML reads it: a double-quoted one without its quotes. */
function unquote(v: string): string {
  if (!v.startsWith('"')) return v;
  try {
    return String(JSON.parse(v));
  } catch {
    return v;
  }
}
