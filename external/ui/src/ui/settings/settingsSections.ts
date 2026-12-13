import { t } from "../i18n/i18n";
import { tSchemaText } from "../i18n/schemaStrings";
import type { JsonSchema } from "./SchemaForm";

export type SectionKind =
  | "array"
  | "object"
  | "group"
  | "skills"
  | "mcp"
  | "subagents"
  | "appearance"
  | "general"
  | "sessions"
  | "status";

/** The MCP servers tab: its id stays the old key's, the address #/settings/mcp_servers. */
export const MCP_SECTION_ID = "mcp_servers";

export type SectionDescriptor = {
  /** Unique id: a config key, or a synthetic id ("system", "appearance", "general", "sessions_manager"). */
  id: string;
  /** Tab label. */
  label: string;
  /** Short (3–5 word) blurb shown under the label on the mobile tile grid. */
  description?: string | undefined;
  kind: SectionKind;
  /** Config key for array/object sections. */
  schemaKey?: string | undefined;
  /** For array sections: which item field labels each row in the list. */
  labelField?: string | undefined;
  /** For group sections: config keys grouped under this tab. */
  childKeys?: string[] | undefined;
};

/**
 * Config keys never shown as their own schema tab. `ui` (ui.locale) is edited
 * by the language picker in the Appearance tab; a raw schema
 * form for it would be a duplicate control. The key still round-trips through
 * the footer Save because the whole config doc is PUT back unchanged.
 */
const HIDDEN_KEYS = ["ui"];

const SECTION_LABEL_KEYS = {
  appearance: "settings.section.appearance.label",
  sessions_manager: "settings.section.sessions_manager.label",
  status: "settings.section.status.label",
  general: "settings.section.general.label",
  providers: "settings.section.providers.label",
  models: "settings.section.models.label",
  toolsets: "settings.section.toolsets.label",
  autocomplete: "settings.section.autocomplete.label",
  agent: "settings.section.agent.label",
  supervisor: "settings.section.supervisor.label",
  tools: "settings.section.tools.label",
  mcp_servers: "settings.section.mcp_servers.label",
  skills: "settings.section.skills.label",
  memory: "settings.section.memory.label",
  decisions: "settings.section.decisions.label",
  system: "settings.section.system.label",
  compaction: "settings.section.compaction.label",
  subagents: "settings.section.subagents.label",
  hooks: "settings.section.hooks.label",
  scheduler: "settings.section.scheduler.label",
  logger: "settings.section.logger.label",
  metrics: "settings.section.metrics.label",
  title: "settings.section.title.label",
  browser: "settings.section.browser.label",
  vcs: "settings.section.vcs.label",
  debug: "settings.section.debug.label",
  gateways: "settings.section.gateways.label",
  swarm: "settings.section.swarm.label",
} as const;

/**
 * i18n keys for the mobile tile blurbs, keyed by section id. Schema
 * `description` strings are full sentences (or missing), so these curated 3–5
 * word summaries keep the tiles readable; unmapped keys fall back to the schema
 * description. Values are translation keys resolved at render time so a locale
 * switch re-renders the tiles.
 */
const SECTION_DESC_KEYS = {
  appearance: "settings.section.appearance.desc",
  sessions_manager: "settings.section.sessions_manager.desc",
  status: "settings.section.status.desc",
  general: "settings.section.general.desc",
  providers: "settings.section.providers.desc",
  models: "settings.section.models.desc",
  toolsets: "settings.section.toolsets.desc",
  agent: "settings.section.agent.desc",
  supervisor: "settings.section.supervisor.desc",
  tools: "settings.section.tools.desc",
  mcp_servers: "settings.section.mcp_servers.desc",
  skills: "settings.section.skills.desc",
  memory: "settings.section.memory.desc",
  decisions: "settings.section.decisions.desc",
  system: "settings.section.system.desc",
  compaction: "settings.section.compaction.desc",
  subagents: "settings.section.subagents.desc",
  hooks: "settings.section.hooks.desc",
  scheduler: "settings.section.scheduler.desc",
  logger: "settings.section.logger.desc",
  metrics: "settings.section.metrics.desc",
  autocomplete: "settings.section.autocomplete.desc",
  title: "settings.section.title.desc",
  browser: "settings.section.browser.desc",
  vcs: "settings.section.vcs.desc",
  debug: "settings.section.debug.desc",
  gateways: "settings.section.gateways.desc",
  swarm: "settings.section.swarm.desc",
} as const;

/** Label for a route while its schema is loading. */
export function knownSectionLabel(id: string): string | null {
  const key = SECTION_LABEL_KEYS[id as keyof typeof SECTION_LABEL_KEYS];
  return key ? t(key) : null;
}

/**
 * Config keys folded into the single "Prompts" tab (rarely edited), which
 * closes the list of schema tabs. The scheduler, the logger and the gateways
 * are features of their own and have tabs; the `sessions` section belongs to
 * the Sessions tab.
 */
export const SYSTEM_KEYS = ["prompts", "instructions"];

/** The config section the Sessions tab edits above its table. */
export const SESSIONS_CONFIG_KEY = "sessions";

/** Array sections shown as master–detail lists, with the field used as the row label. */
export const ARRAY_LABEL_FIELDS: Record<string, string> = {
  providers: "name",
  models: "model",
  toolsets: "name",
};

/**
 * Section ids that have a curated i18n blurb (`settings.section.<id>.desc`) for
 * the mobile tile grid. Schema `description` strings are full sentences (or
 * missing), so these short 3–5 word summaries keep the tiles readable; unmapped
 * keys fall back to the schema description.
 */
const SECTION_DESC_IDS = new Set([
  "general",
  "appearance",
  "sessions_manager",
  "status",
  "providers",
  "models",
  "toolsets",
  "agent",
  "supervisor",
  "compaction",
  "autocomplete",
  "tools",
  "subagents",
  "hooks",
  "mcp_servers",
  "skills",
  "memory",
  "decisions",
  "title",
  "browser",
  "vcs",
  "debug",
  "scheduler",
  "logger",
  "metrics",
  "gateways",
  "system",
  "swarm",
]);

/**
 * i18n keys for known section labels (`settings.section.<id>.label`). The
 * schema `title` is written as a form heading and reads as a sentence, which
 * does not fit the tab rail or the 2-wide mobile tile grid; these curated
 * short forms do. Unknown schema sections keep their server-provided title.
 */
/** Resolve a tile blurb: curated i18n summary first, then the schema description. */
function descFor(id: string, sub?: JsonSchema): string | undefined {
  if (SECTION_DESC_IDS.has(id)) {
    return t(`settings.section.${id}.desc`);
  }
  return tSchemaText(sub?.description) || undefined;
}

/** Resolve a section label: curated short i18n form first, then the schema title. */
function labelFor(id: string, sub?: JsonSchema): string {
  const key = SECTION_LABEL_KEYS[id as keyof typeof SECTION_LABEL_KEYS];
  return key ? t(key) : tSchemaText(sub?.title) || id;
}

/**
 * deriveSettingsSections turns the root config JSON Schema into ordered tab
 * descriptors. Top-level schema properties map 1:1 to tabs (using the schema's
 * `x-foxxycode-property-order` and each property's `title`), except that the rarely
 * edited tail keys are folded into a single "Prompts" tab and three synthetic
 * tabs lead the list: "General" (the default tab),
 * "Appearance" (theme and language) and "Sessions" (the stored
 * history as a table). All three are present even when no schema is available.
 */
export function deriveSettingsSections(
  schema: JsonSchema | null | undefined,
  opts: {
    /**
     * The page is on a swarm relay. A relay has no sessions, so the Sessions
     * tab is left out even before (or without) a schema that says so.
     */
    relay?: boolean;
  } = {},
): SectionDescriptor[] {
  const general: SectionDescriptor = {
    id: "general",
    label: labelFor("general"),
    description: descFor("general"),
    kind: "general",
  };
  const appearance: SectionDescriptor = {
    id: "appearance",
    label: labelFor("appearance"),
    description: descFor("appearance"),
    kind: "appearance",
  };

  // The stored history: this tab reads and prunes session bundles over
  // /foxxycode/sessions, and once the schema is in it also edits the `sessions`
  // config section (where the bundles are stored) above the table. Its id is
  // sessions_manager because `sessions` is that config key.
  const sessionsManager: SectionDescriptor = {
    id: "sessions_manager",
    label: labelFor("sessions_manager"),
    description: descFor("sessions_manager"),
    kind: "sessions",
    schemaKey: SESSIONS_CONFIG_KEY,
  };

  // What this installation is and what needs attention, read from
  // /foxxycode/status. The id is not `system`, which is the Prompts tab.
  const status: SectionDescriptor = {
    id: "status",
    label: labelFor("status"),
    description: t(SECTION_DESC_KEYS.status),
    kind: "status",
  };

  // A relay's form (config.RelayUISchemaMap) says it is one; the stored
  // sessions the Sessions tab manages and the status route exist only on an
  // agent.
  const relay = opts.relay === true || schema?.["x-foxxycode-relay"] === true;
  const head = relay
    ? [appearance]
    : [general, appearance, sessionsManager, status];
  if (!schema || schema.type !== "object" || !schema.properties) {
    return head;
  }

  const props = schema.properties;
  const order =
    schema["x-foxxycode-property-order"] &&
    schema["x-foxxycode-property-order"].length
      ? schema["x-foxxycode-property-order"]
      : Object.keys(props).sort();

  const out: SectionDescriptor[] = [];
  const seen = new Set<string>();
  let system: SectionDescriptor | null = null;

  const emit = (key: string) => {
    const sub = props[key];
    if (!sub || seen.has(key) || HIDDEN_KEYS.includes(key)) {
      return;
    }
    seen.add(key);
    if (key === SESSIONS_CONFIG_KEY) {
      return;
    }
    if (SYSTEM_KEYS.includes(key)) {
      system ??= {
        id: "system",
        label: labelFor("system"),
        description: descFor("system"),
        kind: "group",
        childKeys: SYSTEM_KEYS.filter((k) => props[k] !== undefined),
      };
      return;
    }
    if (key === "skills") {
      out.push({
        id: key,
        label: labelFor(key, sub),
        description: descFor(key, sub),
        kind: "skills",
        schemaKey: key,
      });
      return;
    }
    // Subagents is a hybrid tab: the generated form for the config section,
    // plus the definition catalog with the per-workspace approvals, which are
    // receipts rather than configuration.
    if (key === "subagents") {
      out.push({
        id: key,
        label: labelFor(key, sub),
        description: descFor(key, sub),
        kind: "subagents",
        schemaKey: key,
      });
      return;
    }
    if (key in ARRAY_LABEL_FIELDS) {
      out.push({
        id: key,
        label: labelFor(key, sub),
        description: descFor(key, sub),
        kind: "array",
        schemaKey: key,
        labelField: ARRAY_LABEL_FIELDS[key],
      });
      return;
    }
    out.push({
      id: key,
      label: labelFor(key, sub),
      description: descFor(key, sub),
      kind: "object",
      schemaKey: key,
    });
    // The MCP servers tab follows Tools. It edits no key of the settings
    // document: the servers live in <home>/mcp.json and the project's
    // .foxxycode/mcp.json and the tab drives /foxxycode/mcp*, so no schema property
    // brings it in (the old mcp_servers key is gone from config.yaml).
    if (key === "tools") {
      out.push({
        id: MCP_SECTION_ID,
        label: labelFor(MCP_SECTION_ID),
        description: descFor(MCP_SECTION_ID),
        kind: "mcp",
      });
    }
  };

  for (const key of order) {
    emit(key);
  }
  // Cover any properties not named in the order array.
  for (const key of Object.keys(props).sort()) {
    emit(key);
  }

  if (system) {
    out.push(system);
  }
  return [...head, ...out];
}

/**
 * Dictionary keys of the names and descriptions a settings tab draws outside
 * the schema: an override's texts and the headings of the blocks drawn by hand.
 * The drawing and the settings search both read them from here.
 */
export type DrawnText = { label?: string; desc?: string };

export const SETTINGS_TEXTS = {
  proxyIgnoreSystem: {
    label: "settings.providerProxy.ignoreSystem",
    desc: "settings.providerProxy.ignoreSystemDesc",
  },
  gatewayProxyIgnoreSystem: {
    label: "settings.providerProxy.ignoreSystem",
    desc: "settings.gatewayProxy.ignoreSystemDesc",
  },
  neuralDeepApiBase: { desc: "neuralDeepApiBase.description" },
  neuralDeepAccount: {
    label: "neuralDeepAuth.fieldLabel",
    desc: "neuralDeepAuth.description",
  },
  codexAccount: {
    label: "codexAuth.fieldLabel",
    desc: "codexAuth.description",
  },
  modelProvider: { label: "settings.field.provider" },
  generalSendMode: { label: "settings.general.sendMode" },
  generalStatusLine: { label: "settings.general.statusLine" },
  appearanceTheme: { label: "appearance.themeLabel" },
  appearanceLanguage: { label: "appearance.languageLabel" },
  appearanceNotifications: { label: "appearance.notificationsLabel" },
  appearanceEditsPresentation: { label: "appearance.editsPresentation.label" },
  sessionsManage: {
    label: "sessions.manage.legend",
    desc: "sessions.manage.lead",
  },
  mcpDiscovery: {
    label: "mcp.discovery.legend",
    desc: "mcp.discovery.description",
  },
  mcpServers: {
    label: "mcp.servers.legend",
    desc: "mcp.servers.description",
  },
  skillsAutoDiscovery: { label: "skills.autoDiscovery.legend" },
  skillsMarketplaces: {
    label: "skills.sources.legend",
    desc: "skills.sources.description",
  },
  skillsInstalled: {
    label: "skills.installed.legend",
    desc: "skills.install.cliHint",
  },
  subagentsCatalog: {
    label: "subagents.catalog.legend",
    desc: "subagents.catalog.description",
  },
  providerModels: { label: "settings.providerModels.legend" },
  systemInstallation: { label: "system.installation" },
  systemSubsystems: { label: "system.subsystems" },
  systemDisk: { label: "system.disk" },
  systemActivity: { label: "system.activity" },
} as const satisfies Record<string, DrawnText>;

export type SettingsTextId = keyof typeof SETTINGS_TEXTS;

/** What an override draws in a field's box, in the page's language. */
export type OverrideTexts = {
  /** The name of the control a search focuses; the result's title. */
  primary: string;
  primaryDesc?: string | undefined;
  /** A second name drawn in the box (the proxy's switch, a model's Provider). */
  second?: string | undefined;
  secondDesc?: string | undefined;
};

/** The data-settings-anchor of a hand-drawn block. */
export function landmarkAnchor(section: string, id: string): string {
  return `landmark:${section}:${id}`;
}
