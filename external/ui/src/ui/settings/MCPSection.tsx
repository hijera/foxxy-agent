import { useCallback, useEffect, useRef, useState } from "react";
import { useT } from "../i18n/I18nProvider";
import type { TranslateParams } from "../i18n/i18n";
import { translate } from "../i18n/i18n";
import { Chevron } from "../components/Chevron";
import { FieldHint, LegendWithHint } from "./FieldHint";
import { IconShield, IconSync } from "./icons";
import { liveSessionId } from "./marketplaces";
import { IconTrash } from "./SchemaForm";
import {
  MCP_SECTION_ID,
  SETTINGS_TEXTS,
  landmarkAnchor,
} from "./settingsSections";
import { Switch } from "./Switch";
import {
  MCP_SERVER_TEMPLATE,
  PROJECT_TRUST_OPTIONS,
  declarationFacts,
  globalMCPPath,
  originLabel,
  parseServerEntryJson,
  serverRowToEntry,
  serverRowToEntryJson,
  showsTrustControl,
  targetLine,
  validateMCPServerName,
  type MCPScope,
  type MCPServerRow,
  type ProjectTrust,
} from "./mcpServerJson";

type MCPList = {
  items: MCPServerRow[];
  /** Effective mcp.project_trust policy for the server's workspace. */
  projectTrust: ProjectTrust;
  /** Workspace the rows were merged for; approvals are recorded against it. */
  workspace: string;
};

/** A listing, or why there is none: the server's own message when it sent one. */
type MCPListResult = { list: MCPList } | { error: string };

function sessionHeaders(
  sessionID: string,
  contentType = false,
): HeadersInit | undefined {
  // A draft kept in the browser is no session of the server's: naming it
  // would get a 404 instead of the server's default workspace.
  const id = liveSessionId(sessionID) ?? "";
  if (!id && !contentType) return undefined;
  const headers: Record<string, string> = {};
  if (id) headers["X-FoxxyCode-Session-ID"] = id;
  if (contentType) headers["Content-Type"] = "application/json";
  return headers;
}

async function fetchServers(
  sessionID: string,
  refresh = false,
): Promise<MCPListResult> {
  let res: Response;
  try {
    const init: RequestInit = {};
    const headers = sessionHeaders(sessionID);
    if (headers) init.headers = headers;
    res = await fetch(`/foxxycode/mcp${refresh ? "?refresh=1" : ""}`, init);
  } catch (err) {
    return { error: err instanceof Error ? err.message : String(err) };
  }
  if (!res.ok) {
    try {
      const j = (await res.json()) as { error?: { message?: string } };
      return { error: j.error?.message || `HTTP ${res.status}` };
    } catch {
      return { error: `HTTP ${res.status}` };
    }
  }
  const data = (await res.json()) as {
    items?: MCPServerRow[];
    project_trust?: ProjectTrust;
    workspace?: string;
  };
  return {
    list: {
      items: data.items ?? [],
      projectTrust: data.project_trust ?? "ask",
      workspace: data.workspace ?? "",
    },
  };
}

async function apiSend(
  sessionID: string,
  path: string,
  method: "POST" | "PUT" | "DELETE",
  body?: unknown,
): Promise<{ ok: boolean; error?: string; status?: number }> {
  const init: RequestInit = { method };
  const headers = sessionHeaders(sessionID, body !== undefined);
  if (headers) init.headers = headers;
  if (body !== undefined) {
    init.body = JSON.stringify(body);
  }
  const res = await fetch(path, init);
  if (!res.ok) {
    try {
      const j = (await res.json()) as { error?: { message?: string } };
      return {
        ok: false,
        error: j.error?.message || `HTTP ${res.status}`,
        status: res.status,
      };
    } catch {
      return { ok: false, error: `HTTP ${res.status}`, status: res.status };
    }
  }
  return { ok: true };
}

function statusTitle(
  row: MCPServerRow,
  t: (key: string, params?: TranslateParams) => string,
): string {
  switch (row.status) {
    case "connected":
      return t("settings.mcp.status.connected", { count: row.tools.length });
    case "error":
      return row.error || t("settings.mcp.status.probeFailed");
    case "disabled":
      return t("settings.mcp.status.disabled");
    case "needs_approval":
      return t("settings.mcp.status.needsApproval");
    case "denied":
      return t("settings.mcp.status.denied");
    default:
      return row.error || t("settings.mcp.status.unsupported");
  }
}

/** Editor state: null = closed; name empty = adding a new server. */
type EditorState = {
  name: string;
  text: string;
  isNew: boolean;
  scope: MCPScope;
  /**
   * Fingerprint of the listed declaration an edit started from. The save
   * sends it back, so the server keeps the values the list hides only for
   * that declaration and refuses (409) one the file rewrote since.
   */
  fingerprint?: string;
};

/**
 * MCPSection is the Settings -> MCP servers tab: the merged server list from
 * the global mcp.json of the agent home and the local ./.foxxycode/mcp.json in
 * the Cursor style — status dot, scope badge, server switch, expandable
 * per-tool switches, and a JSON editor for mcp.json entries of either scope.
 * The list never carries an env or header value, only "<redacted>" in its
 * place, which a save sends back to keep the stored value. All actions talk
 * to /foxxycode/mcp* directly; nothing here touches the settings document.
 */
export function MCPSection(props: { activeSessionId?: string }) {
  const { t } = useT();
  const activeSessionId = props.activeSessionId ?? "";
  const [servers, setServers] = useState<MCPServerRow[]>([]);
  const [projectTrust, setProjectTrust] = useState<ProjectTrust>("ask");
  const [workspace, setWorkspace] = useState("");
  const [loading, setLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<Record<string, boolean>>({});
  const [expanded, setExpanded] = useState<Record<string, boolean>>({});
  const [editor, setEditor] = useState<EditorState | null>(null);
  const [editorError, setEditorError] = useState<string | null>(null);
  const [editorBusy, setEditorBusy] = useState(false);
  // Generations order overlapping loads: only the latest fetch applies its
  // result or error. A slow refresh finishing after a mutation's reload must
  // neither overwrite the newer rows nor report its failure. Flags are still
  // cleared unconditionally in finally - the call set them, so it clears them.
  const loadSeq = useRef(0);

  // firstLoad guards the "Loading…" placeholder so refreshes never collapse
  // the list height (same pattern as the Skills tab). A listing that fails
  // says why - a broken mcp-overrides.json names itself - and keeps the rows
  // an earlier load showed, instead of reading as "no servers configured".
  const loadServers = useCallback(
    async (firstLoad = false, refresh = false) => {
      const seq = ++loadSeq.current;
      if (firstLoad) setLoading(true);
      if (refresh) setRefreshing(true);
      try {
        const result = await fetchServers(activeSessionId, refresh);
        if (seq !== loadSeq.current) return;
        if ("list" in result) {
          setServers(result.list.items);
          setProjectTrust(result.list.projectTrust);
          setWorkspace(result.list.workspace);
          setLoadError(null);
        } else {
          setLoadError(
            translate("settings.mcp.error.load", { message: result.error }),
          );
        }
      } catch (err) {
        if (seq !== loadSeq.current) return;
        setLoadError(
          translate("settings.mcp.error.load", {
            message: err instanceof Error ? err.message : String(err),
          }),
        );
      } finally {
        if (firstLoad) setLoading(false);
        if (refresh) setRefreshing(false);
      }
    },
    [activeSessionId],
  );

  useEffect(() => {
    void loadServers(true);
  }, [loadServers]);

  const withBusy = (key: string, fn: () => Promise<void>) => {
    setBusy((p) => ({ ...p, [key]: true }));
    setError(null);
    void (async () => {
      try {
        await fn();
      } catch (err) {
        setError(
          translate("settings.mcp.error.request", {
            message: err instanceof Error ? err.message : String(err),
          }),
        );
      } finally {
        setBusy((p) => ({ ...p, [key]: false }));
      }
    })();
  };

  // The policy lives here, not in a settings section of its own: it governs
  // exactly the servers listed below. It persists into config.yaml through the
  // MCP API, so it never joins the settings document Save all flow.
  const onProjectTrustChange = (next: ProjectTrust) => {
    withBusy("project-trust", async () => {
      const res = await apiSend(
        activeSessionId,
        "/foxxycode/mcp/project-trust",
        "POST",
        { policy: next },
      );
      if (!res.ok) setError(res.error || t("settings.mcp.error.projectTrust"));
      else await loadServers();
    });
  };

  // Approving binds to the declaration shown in this row; withdrawing takes
  // effect for the next session, not for clients already connected.
  const onToggleTrust = (row: MCPServerRow) => {
    withBusy(row.name, async () => {
      const action = row.trusted ? "untrust" : "trust";
      const res = await apiSend(
        activeSessionId,
        `/foxxycode/mcp/${encodeURIComponent(row.name)}/${action}`,
        "POST",
        row.trusted ? undefined : { fingerprint: row.fingerprint ?? "" },
      );
      if (!res.ok) {
        setError(
          res.error ||
            t(
              row.trusted
                ? "settings.mcp.error.untrust"
                : "settings.mcp.error.trust",
              {
                name: row.name,
              },
            ),
        );
      } else {
        await loadServers();
      }
    });
  };

  const onToggleServer = (row: MCPServerRow) => {
    withBusy(row.name, async () => {
      const action = row.enabled ? "disable" : "enable";
      const res = await apiSend(
        activeSessionId,
        `/foxxycode/mcp/${encodeURIComponent(row.name)}/${action}`,
        "POST",
      );
      if (!res.ok) {
        setError(
          res.error ||
            t(
              row.enabled
                ? "settings.mcp.error.disableServer"
                : "settings.mcp.error.enableServer",
              { name: row.name },
            ),
        );
      } else await loadServers();
    });
  };

  // There is no dedicated endpoint for this flag: the row is written back as a
  // whole mcp.json entry, the same way the JSON editor saves it. Turning the
  // flag off drops the key rather than writing an explicit false, so the file
  // keeps only what the operator actually chose.
  const onToggleInsecure = (row: MCPServerRow) => {
    withBusy(row.name, async () => {
      const entry = serverRowToEntry(row);
      if (row.insecure_skip_verify) delete entry.insecureSkipVerify;
      else entry.insecureSkipVerify = true;
      const scope = row.origin === "home" ? "global" : "local";
      const query = new URLSearchParams({ scope });
      if (row.fingerprint) query.set("fingerprint", row.fingerprint);
      const res = await apiSend(
        activeSessionId,
        `/foxxycode/mcp/${encodeURIComponent(row.name)}?${query.toString()}`,
        "PUT",
        entry,
      );
      if (!res.ok) {
        setError(
          res.error ||
            t("settings.mcp.error.insecureToggle", { name: row.name }),
        );
      } else await loadServers();
    });
  };

  const onToggleTool = (row: MCPServerRow, tool: string, enabled: boolean) => {
    withBusy(`${row.name}__${tool}`, async () => {
      const action = enabled ? "disable" : "enable";
      const res = await apiSend(
        activeSessionId,
        `/foxxycode/mcp/${encodeURIComponent(row.name)}/tools/${encodeURIComponent(tool)}/${action}`,
        "POST",
      );
      if (!res.ok) {
        setError(
          res.error ||
            t(
              enabled
                ? "settings.mcp.error.disableTool"
                : "settings.mcp.error.enableTool",
              { tool },
            ),
        );
      } else await loadServers();
    });
  };

  const onDelete = (row: MCPServerRow) => {
    withBusy(row.name, async () => {
      const res = await apiSend(
        activeSessionId,
        `/foxxycode/mcp/${encodeURIComponent(row.name)}`,
        "DELETE",
      );
      if (!res.ok) {
        setError(
          res.error || t("settings.mcp.error.deleteServer", { name: row.name }),
        );
      } else await loadServers();
    });
  };

  const openAdd = () => {
    setEditorError(null);
    setEditor({
      name: "",
      text: MCP_SERVER_TEMPLATE,
      isNew: true,
      scope: "local",
    });
  };

  const openEdit = (row: MCPServerRow) => {
    setEditorError(null);
    // Editing writes back to the file that owns the row: origin home lives in
    // the agent home's mcp.json, project in the local ./.foxxycode/mcp.json.
    setEditor({
      name: row.name,
      text: serverRowToEntryJson(row),
      isNew: false,
      scope: row.origin === "home" ? "global" : "local",
      ...(row.fingerprint ? { fingerprint: row.fingerprint } : {}),
    });
  };

  const onEditorSave = () => {
    if (!editor) return;
    const nameErr = validateMCPServerName(editor.name);
    if (nameErr) {
      setEditorError(t(nameErr));
      return;
    }
    const { entry, error: parseErr } = parseServerEntryJson(editor.text);
    if (parseErr || !entry) {
      setEditorError(
        parseErr ? t(parseErr) : t("settings.mcp.validation.invalidEntry"),
      );
      return;
    }
    setEditorBusy(true);
    setEditorError(null);
    void (async () => {
      try {
        const query = new URLSearchParams({ scope: editor.scope });
        if (!editor.isNew && editor.fingerprint) {
          query.set("fingerprint", editor.fingerprint);
        }
        const res = await apiSend(
          activeSessionId,
          `/foxxycode/mcp/${encodeURIComponent(editor.name.trim())}?${query.toString()}`,
          "PUT",
          entry,
        );
        if (res.status === 409) {
          // The file holds another declaration than the one this edit
          // started from: the editor text is stale, so it stays open with
          // the reason and the list shows what the file holds now.
          setEditorError(translate("mcp.error.saveChanged"));
          await loadServers();
        } else if (!res.ok) {
          setEditorError(
            res.error || translate("settings.mcp.error.saveServer"),
          );
        } else {
          setEditor(null);
          await loadServers();
        }
      } catch (err) {
        const message = err instanceof Error ? err.message : String(err);
        setEditorError(
          `${translate("settings.mcp.error.saveServer")}: ${message}`,
        );
      } finally {
        setEditorBusy(false);
      }
    })();
  };

  return (
    <div className="settings-mcp-section">
      <fieldset
        className="settings-fieldset mcp-discovery-box"
        data-settings-anchor={landmarkAnchor(MCP_SECTION_ID, "discovery")}
      >
        <LegendWithHint
          label={t(SETTINGS_TEXTS.mcpDiscovery.label)}
          description={t(SETTINGS_TEXTS.mcpDiscovery.desc)}
        />
        <span className="settings-label settings-label-with-hint">
          <label htmlFor="mcp-project-trust">
            {t("mcp.discovery.projectServersLabel")}
          </label>
          <FieldHint
            label={t("mcp.discovery.projectServersLabel")}
            text={t("mcp.discovery.description")}
          />
        </span>
        <select
          id="mcp-project-trust"
          className="settings-input"
          value={projectTrust}
          disabled={!!busy["project-trust"]}
          onChange={(e) => onProjectTrustChange(e.target.value as ProjectTrust)}
          data-testid="mcp-project-trust"
        >
          {PROJECT_TRUST_OPTIONS.map((opt) => (
            <option key={opt.value} value={opt.value}>
              {t(opt.labelKey)}
            </option>
          ))}
        </select>
      </fieldset>

      <fieldset
        className="settings-fieldset mcp-servers-box"
        data-settings-anchor={landmarkAnchor(MCP_SECTION_ID, "servers")}
      >
        <LegendWithHint
          label={t(SETTINGS_TEXTS.mcpServers.label)}
          description={t(SETTINGS_TEXTS.mcpServers.desc)}
        />

        <div className="mcp-toolbar">
          <button
            type="button"
            className="settings-btn"
            onClick={openAdd}
            data-testid="mcp-add-server"
          >
            {t("settings.mcp.addServer")}
          </button>
          <button
            type="button"
            className="settings-btn settings-btn-icon"
            disabled={refreshing}
            onClick={() => void loadServers(false, true)}
            title={t("settings.mcp.refreshTitle")}
            aria-label={t("settings.mcp.refreshAriaLabel")}
            data-testid="mcp-refresh"
          >
            <IconSync />
          </button>
        </div>

        {error ? (
          <p className="settings-error" data-testid="mcp-request-error">
            {error}
          </p>
        ) : null}
        {loadError ? (
          <p className="settings-error" data-testid="mcp-load-error">
            {loadError}
          </p>
        ) : null}

        {/*
          A new entry is edited above the list, and so is one whose row the
          last reload no longer lists (deleted from its file while the card
          was open), so its text and the reason of the refused save stay.
        */}
        {editor &&
        (editor.isNew || !servers.some((r) => r.name === editor.name)) ? (
          <MCPEditorCard
            editor={editor}
            error={editorError}
            busy={editorBusy}
            globalPath={globalMCPPath(servers)}
            onChange={setEditor}
            onSave={onEditorSave}
            onCancel={() => setEditor(null)}
          />
        ) : null}

        {servers.length === 0 ? (
          loading ? (
            <p className="settings-muted">{t("settings.mcp.loading")}</p>
          ) : loadError ? null : (
            <p className="settings-muted">
              {t("settings.mcp.empty.start")} <code>./.foxxycode/mcp.json</code>{" "}
              {t("settings.mcp.empty.orGlobal")}{" "}
              <code>~/.foxxycode/mcp.json</code>;{" "}
              {t("settings.mcp.empty.orConfig")} <code>mcp_servers</code>{" "}
              {t("settings.mcp.empty.inConfig")} <code>config.yaml</code>.
            </p>
          )
        ) : (
          <ul className="mcp-list" data-testid="mcp-list">
            {servers.map((row) => {
              const isOpen = !!expanded[row.name];
              return (
                <li
                  key={row.name}
                  className={`mcp-list-item${row.enabled ? "" : " is-disabled"}`}
                >
                  <div className="mcp-list-item-head">
                    <button
                      type="button"
                      className="mcp-expand-btn"
                      onClick={() =>
                        setExpanded((p) => ({ ...p, [row.name]: !isOpen }))
                      }
                      title={
                        isOpen
                          ? t("settings.mcp.collapseTools")
                          : t("settings.mcp.expandTools")
                      }
                      aria-label={t(
                        isOpen
                          ? "settings.mcp.collapseToolsAriaLabel"
                          : "settings.mcp.expandToolsAriaLabel",
                        { name: row.name },
                      )}
                      aria-expanded={isOpen}
                      data-testid={`mcp-expand-${row.name}`}
                    >
                      <Chevron open={isOpen} />
                    </button>
                    <Switch
                      checked={row.enabled}
                      disabled={!!busy[row.name]}
                      onChange={() => onToggleServer(row)}
                      title={
                        row.enabled
                          ? t("mcp.switch.enabledTitle")
                          : t("mcp.switch.disabledTitle")
                      }
                      ariaLabel={t(
                        row.enabled
                          ? "mcp.switch.disableAria"
                          : "mcp.switch.enableAria",
                        { name: row.name },
                      )}
                      dataTestId={`mcp-toggle-${row.name}`}
                    />
                    <span
                      className={`mcp-status-dot is-${row.status}`}
                      title={statusTitle(row, t)}
                      data-testid={`mcp-status-${row.name}`}
                    />
                    <div className="mcp-list-item-text">
                      <div className="skills-list-item-name">
                        {row.name}
                        <span
                          className="skills-list-item-badge"
                          title={t("settings.mcp.definedIn", {
                            origin: originLabel(row.origin, row.source_path),
                          })}
                        >
                          {t(
                            row.source === "local"
                              ? "settings.mcp.scope.local"
                              : "settings.mcp.scope.global",
                          )}
                        </span>
                        {row.transport !== "stdio" ? (
                          <span className="skills-list-item-badge mcp-badge-transport">
                            {row.transport}
                          </span>
                        ) : null}
                      </div>
                      <div className="skills-list-item-desc mcp-command">
                        {row.status === "error" || row.status === "unsupported"
                          ? row.error
                          : targetLine(row)}
                      </div>
                    </div>
                    {showsTrustControl(row, projectTrust) ? (
                      <button
                        type="button"
                        className={`settings-btn settings-btn-icon${row.trusted ? "" : " settings-btn-approve"}`}
                        disabled={!!busy[row.name]}
                        onClick={() => onToggleTrust(row)}
                        title={
                          row.trusted
                            ? t("settings.mcp.trust.approvedTitle", {
                                digest: row.fingerprint ?? "",
                              })
                            : t("settings.mcp.trust.approveTitle", {
                                target: targetLine(row),
                              })
                        }
                        aria-label={t(
                          row.trusted
                            ? "settings.mcp.trust.withdrawAria"
                            : "settings.mcp.trust.approveAria",
                          { name: row.name },
                        )}
                        data-testid={`mcp-trust-${row.name}`}
                      >
                        <IconShield />
                      </button>
                    ) : null}
                    <button
                      type="button"
                      className="settings-btn settings-btn-icon"
                      onClick={() => openEdit(row)}
                      title={t("mcp.edit.title", {
                        origin: originLabel(row.origin, row.source_path),
                      })}
                      aria-label={t("mcp.edit.aria", { name: row.name })}
                      data-testid={`mcp-edit-${row.name}`}
                    >
                      <svg
                        width="15"
                        height="15"
                        viewBox="0 0 24 24"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="1.9"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                        aria-hidden
                      >
                        <path d="M17 3a2.85 2.83 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5Z" />
                      </svg>
                    </button>
                    <button
                      type="button"
                      className="settings-btn settings-btn-icon settings-btn-danger"
                      disabled={!!busy[row.name]}
                      onClick={() => onDelete(row)}
                      title={t("mcp.delete.title", {
                        origin: originLabel(row.origin, row.source_path),
                      })}
                      aria-label={t("mcp.delete.aria", { name: row.name })}
                      data-testid={`mcp-delete-${row.name}`}
                    >
                      <IconTrash />
                    </button>
                  </div>

                  {/*
                    Only remote transports have a certificate to check. The row
                    is shown for every url server, not just https ones, so a
                    flag already saved on an http entry stays visible.
                  */}
                  {row.url ? (
                    <div className="mcp-insecure-row">
                      <label title={t("settings.mcp.insecureTls.title")}>
                        <input
                          type="checkbox"
                          checked={!!row.insecure_skip_verify}
                          disabled={!!busy[row.name]}
                          onChange={() => onToggleInsecure(row)}
                          data-testid={`mcp-insecure-${row.name}`}
                        />
                        {t("settings.mcp.insecureTls.label")}
                      </label>
                    </div>
                  ) : null}

                  {row.status === "needs_approval" ||
                  row.status === "denied" ? (
                    <div
                      className="mcp-trust-note"
                      data-testid={`mcp-trust-note-${row.name}`}
                    >
                      {row.status === "denied" ? (
                        <p>
                          {t("settings.mcp.trust.note.deniedStart")}{" "}
                          <code>mcp.project_trust: deny</code>
                          {t("settings.mcp.trust.note.deniedEnd")}
                        </p>
                      ) : (
                        <>
                          <p>
                            {t("settings.mcp.trust.note.declaredBy")}{" "}
                            <code>
                              {row.source_path ?? "./.foxxycode/mcp.json"}
                            </code>
                            {t("settings.mcp.trust.note.travels")}
                          </p>
                          <dl className="mcp-trust-facts">
                            {declarationFacts(row).map((fact) => (
                              <div key={fact.labelKey}>
                                <dt>{t(fact.labelKey)}</dt>
                                <dd>
                                  <code>
                                    {fact.valueKey
                                      ? t(fact.valueKey)
                                      : fact.value}
                                  </code>
                                </dd>
                              </div>
                            ))}
                            <div>
                              <dt>{t("settings.mcp.trust.note.in")}</dt>
                              <dd>
                                <code>
                                  {workspace ||
                                    t(
                                      "settings.mcp.trust.note.workspaceFallback",
                                    )}
                                </code>
                              </dd>
                            </div>
                          </dl>
                          <p>{t("settings.mcp.trust.note.namesOnly")}</p>
                        </>
                      )}
                    </div>
                  ) : null}

                  {editor && !editor.isNew && editor.name === row.name ? (
                    <MCPEditorCard
                      editor={editor}
                      error={editorError}
                      busy={editorBusy}
                      globalPath={globalMCPPath(servers)}
                      onChange={setEditor}
                      onSave={onEditorSave}
                      onCancel={() => setEditor(null)}
                    />
                  ) : null}

                  {isOpen ? (
                    row.tools.length === 0 ? (
                      <p className="settings-muted mcp-tools-empty">
                        {row.status === "connected"
                          ? t("settings.mcp.noTools")
                          : t("settings.mcp.noToolsUnreachable")}
                      </p>
                    ) : (
                      <ul
                        className="mcp-tools"
                        data-testid={`mcp-tools-${row.name}`}
                      >
                        {row.tools.map((tool) => (
                          <li
                            key={tool.name}
                            className={`mcp-tool-row${tool.enabled ? "" : " is-disabled"}`}
                          >
                            <Switch
                              checked={tool.enabled}
                              disabled={
                                !!busy[`${row.name}__${tool.name}`] ||
                                !row.enabled
                              }
                              onChange={() =>
                                onToggleTool(row, tool.name, tool.enabled)
                              }
                              title={
                                !row.enabled
                                  ? t("settings.mcp.serverDisabled")
                                  : tool.enabled
                                    ? t("settings.mcp.enabledClickToDisable")
                                    : t("settings.mcp.disabledClickToEnable")
                              }
                              ariaLabel={t(
                                tool.enabled
                                  ? "settings.mcp.disableToolAriaLabel"
                                  : "settings.mcp.enableToolAriaLabel",
                                { tool: tool.name, server: row.name },
                              )}
                              dataTestId={`mcp-tool-toggle-${row.name}-${tool.name}`}
                            />
                            <div className="mcp-tool-text">
                              <div className="mcp-tool-name">{tool.name}</div>
                              {tool.description ? (
                                <div className="skills-list-item-desc">
                                  {tool.description}
                                </div>
                              ) : null}
                            </div>
                          </li>
                        ))}
                      </ul>
                    )
                  ) : null}
                </li>
              );
            })}
          </ul>
        )}
      </fieldset>
    </div>
  );
}

/** Cursor-style JSON editor card for one .foxxycode/mcp.json entry. */
function MCPEditorCard(props: {
  editor: EditorState;
  error: string | null;
  busy: boolean;
  globalPath: string;
  onChange: (next: EditorState) => void;
  onSave: () => void;
  onCancel: () => void;
}) {
  const { t } = useT();
  const { editor, error, busy, globalPath, onChange, onSave, onCancel } = props;
  return (
    <div className="mcp-editor" data-testid="mcp-editor">
      {editor.isNew ? (
        <input
          className="settings-input"
          type="text"
          placeholder={t("settings.mcp.editor.namePlaceholder")}
          value={editor.name}
          onChange={(e) => onChange({ ...editor, name: e.target.value })}
          aria-label={t("settings.mcp.editor.nameAriaLabel")}
          data-testid="mcp-editor-name"
        />
      ) : null}
      {editor.isNew ? (
        <div
          className="mcp-editor-scope"
          role="radiogroup"
          aria-label={t("settings.mcp.editor.scopeAriaLabel")}
        >
          <label className="mcp-editor-scope-option">
            <input
              type="radio"
              name="mcp-editor-scope"
              checked={editor.scope === "local"}
              onChange={() => onChange({ ...editor, scope: "local" })}
              data-testid="mcp-editor-scope-local"
            />
            <span>
              {t("settings.mcp.editor.scopeLocal")} —{" "}
              <code>./.foxxycode/mcp.json</code>
            </span>
          </label>
          <label className="mcp-editor-scope-option">
            <input
              type="radio"
              name="mcp-editor-scope"
              checked={editor.scope === "global"}
              onChange={() => onChange({ ...editor, scope: "global" })}
              data-testid="mcp-editor-scope-global"
            />
            <span>
              {t("settings.mcp.editor.scopeGlobal")} — <code>{globalPath}</code>
            </span>
          </label>
        </div>
      ) : null}
      <textarea
        className="settings-input mcp-editor-json"
        rows={8}
        spellCheck={false}
        value={editor.text}
        onChange={(e) => onChange({ ...editor, text: e.target.value })}
        aria-label={t("settings.mcp.editor.jsonAriaLabel")}
        data-testid="mcp-editor-json"
      />
      <p className="settings-field-desc">
        {t("settings.mcp.editor.descriptionStart")} <code>mcpServers</code>{" "}
        {t("settings.mcp.editor.descriptionEntry")} <code>command</code>/
        <code>args</code>/<code>env</code>{" "}
        {t("settings.mcp.editor.descriptionOptions")} <code>disabled</code>{" "}
        {t("settings.mcp.editor.descriptionAnd")} <code>disabledTools</code>.{" "}
        {t("settings.mcp.editor.savedTo")}{" "}
        <code>
          {editor.scope === "global" ? globalPath : "./.foxxycode/mcp.json"}
        </code>
        .
      </p>
      {editor.isNew ? null : (
        <p className="settings-field-desc" data-testid="mcp-editor-values-hint">
          {t("mcp.editor.valuesHint", { placeholder: "<redacted>" })}
        </p>
      )}
      {error ? <p className="settings-error">{error}</p> : null}
      <div className="mcp-editor-actions">
        <button
          type="button"
          className="settings-btn settings-btn-primary"
          disabled={busy}
          onClick={onSave}
          data-testid="mcp-editor-save"
        >
          {t("settings.mcp.editor.save")}
        </button>
        <button
          type="button"
          className="settings-btn"
          disabled={busy}
          onClick={onCancel}
        >
          {t("settings.mcp.editor.cancel")}
        </button>
      </div>
    </div>
  );
}
