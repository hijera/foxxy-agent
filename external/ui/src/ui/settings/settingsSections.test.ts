import { expect, test } from "vitest";
import { initLocale } from "../i18n/i18n";
import { deriveSettingsSections, knownSectionLabel } from "./settingsSections";
import type { JsonSchema } from "./SchemaForm";

// Mirrors the top-level shape + order produced by Go UISchemaMap().
const rootSchema: JsonSchema = {
  type: "object",
  "x-foxxycode-property-order": [
    "providers",
    "models",
    "agent",
    "compaction",
    "memory",
    "decisions",
    "tools",
    "subagents",
    "skills",
    "memory",
    "scheduler",
    "prompts",
    "instructions",
    "logger",
    "sessions",
    "gateways",
    "ui",
  ],
  properties: {
    providers: {
      type: "array",
      title: "LLM providers",
      items: { type: "object" },
    },
    models: {
      type: "array",
      title: "Logical models",
      items: { type: "object" },
    },
    agent: { type: "object", title: "ReAct agent", properties: {} },
    compaction: { type: "object", title: "Context compaction", properties: {} },
    tools: { type: "object", title: "Tools and permissions", properties: {} },
    subagents: { type: "object", title: "Subagents", properties: {} },
    skills: { type: "object", title: "Skills", properties: {} },
    memory: { type: "object", title: "Memory", properties: {} },
    decisions: {
      type: "object",
      title: "Command safety (decisions)",
      properties: {},
    },
    scheduler: { type: "object", title: "Scheduler", properties: {} },
    prompts: { type: "object", title: "Prompts", properties: {} },
    instructions: { type: "object", title: "Instructions", properties: {} },
    logger: { type: "object", title: "Logger", properties: {} },
    sessions: { type: "object", title: "Sessions", properties: {} },
    gateways: { type: "object", title: "Messenger gateways", properties: {} },
    ui: { type: "object", title: "UI", properties: {} },
  },
} as unknown as JsonSchema;

test("derives tabs in schema order with General and Appearance first and System group", () => {
  const sections = deriveSettingsSections(rootSchema);
  const ids = sections.map((s) => s.id);
  expect(ids).toEqual([
    "general",
    "appearance",
    "sessions_manager",
    "providers",
    "models",
    "agent",
    "compaction",
    "memory",
    "decisions",
    "tools",
    "mcp_servers",
    "subagents",
    "skills",
    "scheduler",
    "logger",
    "gateways",
    "system",
  ]);
});

test("the ui schema key is hidden — its locale is edited by the General picker", () => {
  const ids = deriveSettingsSections(rootSchema).map((s) => s.id);
  expect(ids).not.toContain("ui");
});

test("array sections carry their label field", () => {
  const byId = Object.fromEntries(
    deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
  );
  expect(byId.providers!.kind).toBe("array");
  expect(byId.providers!.labelField).toBe("name");
  expect(byId.models!.kind).toBe("array");
  expect(byId.models!.labelField).toBe("model");
});

// The logger and the messenger gateways are features with tabs of their own.
test("the logger and the gateways are tabs of their own, out of System", () => {
  const byId = Object.fromEntries(
    deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
  );
  expect(byId.logger?.kind).toBe("object");
  expect(byId.logger?.label).toBe("Logger");
  expect(byId.gateways?.kind).toBe("object");
  expect(byId.gateways?.label).toBe("Gateways");
  expect(byId.gateways?.description).toBe("Telegram and Pachca bots");
});

test("mcp_servers is its own managed tab", () => {
  const byId = Object.fromEntries(
    deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
  );
  expect(byId.mcp_servers!.kind).toBe("mcp");
});

// Hybrid tab: the generated form still edits the config section, so the tab
// keeps its schema key, while the kind routes it to the panel that also lists
// the definitions and records approvals.
test("subagents is a hybrid tab that keeps its schema key", () => {
  const byId = Object.fromEntries(
    deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
  );
  expect(byId.subagents!.kind).toBe("subagents");
  expect(byId.subagents!.schemaKey).toBe("subagents");
});

// The servers live in mcp.json files, not in the settings document, so no
// schema property names the tab: it follows Tools.
test("the MCP servers tab follows Tools though no schema property names it", () => {
  const sections = deriveSettingsSections(rootSchema);
  const ids = sections.map((s) => s.id);
  expect(ids.indexOf("mcp_servers")).toBe(ids.indexOf("tools") + 1);
  expect(sections.find((s) => s.id === "mcp_servers")?.kind).toBe("mcp");
});

test("System group folds the rarely edited tail keys", () => {
  const system = deriveSettingsSections(rootSchema).find(
    (s) => s.id === "system",
  );
  expect(system?.kind).toBe("group");
  expect(system?.childKeys).toEqual(["prompts", "instructions"]);
});

test("skills is its own combined tab; english labels match schema titles", () => {
  const byId = Object.fromEntries(
    deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
  );
  expect(byId.skills?.kind).toBe("skills");
  expect(byId.agent?.kind).toBe("object");
  expect(byId.agent?.label).toBe("ReAct loop");
  expect(byId.memory?.label).toBe("Memory");
  expect(byId.decisions?.label).toBe("Command safety (decisions)");
  expect(byId.decisions?.description).toBe("Unsafe command screening");
});

test("known section labels and descriptions follow the active locale", () => {
  initLocale("ru");
  try {
    const byId = Object.fromEntries(
      deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
    );
    expect(byId.appearance?.label).toBe("Оформление");
    expect(byId.providers?.label).toBe("Провайдеры LLM");
    expect(byId.tools?.label).toBe("Инструменты и разрешения");
    expect(byId.memory?.label).toBe("Память");
    expect(byId.decisions?.label).toBe("Безопасность команд (decisions)");
    expect(byId.decisions?.description).toBe("Проверка небезопасных команд");
    expect(byId.scheduler?.label).toBe("Планировщик");
    expect(byId.compaction?.label).toBe("Сжатие контекста");
    expect(byId.compaction?.description).toBe("Сжатие истории диалога");
    expect(byId.subagents?.label).toBe("Субагенты");
    expect(byId.subagents?.description).toBe("Пул делегирования и доверие");
  } finally {
    initLocale("en");
  }
});

// Hybrid tab: the generated form still edits the config section, so the tab
// keeps its schema key, while the kind routes it to the panel that also lists
// the definitions and records approvals.
test("subagents is a hybrid tab that keeps its schema key, label and blurb", () => {
  const byId = Object.fromEntries(
    deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
  );
  expect(byId.subagents?.kind).toBe("subagents");
  expect(byId.subagents?.schemaKey).toBe("subagents");
  expect(byId.subagents?.label).toBe("Subagents");
  expect(byId.subagents?.description).toBe("Delegation pool & trust");
});

test("an unknown schema section keeps its server-provided title", () => {
  const schema = {
    ...rootSchema,
    properties: {
      ...rootSchema.properties,
      custom_section: {
        type: "object",
        title: "Custom longer section title",
        properties: {},
      },
    },
    "x-foxxycode-property-order": [
      ...(rootSchema["x-foxxycode-property-order"] as string[]),
      "custom_section",
    ],
  } as unknown as JsonSchema;
  const section = deriveSettingsSections(schema).find(
    (s) => s.id === "custom_section",
  );
  expect(section?.label).toBe("Custom longer section title");
});

test("General, Appearance and Sessions are present even without a schema", () => {
  // All three are client-side tabs: the language and theme pickers edit no
  // schema-driven form and the session table talks to /foxxycode/sessions, so
  // none of them waits for the schema.
  const sections = deriveSettingsSections(null);
  expect(sections.map((s) => s.id)).toEqual([
    "general",
    "appearance",
    "sessions_manager",
  ]);
});

test("the session management tab also edits session storage", () => {
  const byId = Object.fromEntries(
    deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
  );
  // Storage configuration belongs with the stored-session table.
  expect(byId.sessions).toBeUndefined();
  expect(byId.sessions_manager?.kind).toBe("sessions");
  expect(byId.sessions_manager?.schemaKey).toBe("sessions");
  expect(byId.sessions_manager?.label).toBe("Sessions");
  expect(byId.sessions_manager?.description).toBe("Stored chats & cleanup");
});

test("the session management tab follows the active locale", () => {
  initLocale("ru");
  try {
    const byId = Object.fromEntries(
      deriveSettingsSections(rootSchema).map((s) => [s.id, s]),
    );
    expect(byId.sessions_manager?.label).toBe("Сессии");
    expect(byId.sessions_manager?.description).toBe(
      "Сохранённые чаты и очистка",
    );
  } finally {
    initLocale("en");
  }
});

// A relay holds no sessions: its settings form is its deployment and its log
// (config.RelayUISchemaMap), and the Sessions tab, which reads /foxxycode/sessions,
// would only fail there (issue #401).
test("a relay's settings leave out the Sessions tab and name the swarm section", () => {
  const relaySchema = {
    type: "object",
    "x-foxxycode-relay": true,
    "x-foxxycode-property-order": ["swarm", "logger"],
    properties: {
      swarm: { type: "object", title: "Swarm relay", properties: {} },
      logger: { type: "object", title: "Logger", properties: {} },
    },
  };
  const tabs = deriveSettingsSections(relaySchema);
  expect(tabs.map((s) => s.id)).toEqual(["appearance", "swarm", "logger"]);
  expect(tabs.find((s) => s.id === "swarm")?.label).toBe("Swarm relay");
});

// On a relay that predates its settings page the schema is not there at all;
// the app knows it is on a relay and still leaves the Sessions tab out.
test("a relay without a settings page keeps only Appearance", () => {
  expect(
    deriveSettingsSections(null, { relay: true }).map((s) => s.id),
  ).toEqual(["appearance"]);
});

test("the session goal tab is named in the active locale", () => {
  initLocale("ru");
  expect(knownSectionLabel("supervisor")).toBe("Цель сессии");
  initLocale("en");
  expect(knownSectionLabel("supervisor")).toBe("Session goal");
});
