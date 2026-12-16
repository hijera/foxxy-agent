/**
 * The settings snapshot of a session (`internal/session/settings.go`): what the
 * composer's selectors mirror. The server publishes it whole, with a version,
 * whenever any surface changes a setting - a command, the permission dialog,
 * the model's own `switch_model`, a console, an editor - on the turn stream
 * and on `GET /foxxycode/events` (`event: session_settings`), and returns it from
 * `GET /foxxycode/sessions/{id}/messages` and `PATCH /foxxycode/sessions/{id}`.
 */

/** A setting changed for a number of turns (`--once`, `--count=N`). */
export type TurnOverride = {
  setting: string;
  value: string;
  /** Turns that have not started yet. */
  turnsLeft: number;
  /** The running turn holds this value. */
  active?: boolean;
};

export type SessionSettings = {
  sessionId: string;
  version: number;
  model: string;
  reasoning: string;
  reasoningChoices: string[];
  mode: string;
  permissionMode: string;
  configuredPermissionMode: string;
  overrides: TurnOverride[];
  /** The toolsets[] preset the session runs with, "default" for none; empty,
   *  with no choices, while the configuration has no preset. */
  toolset: string;
  /** The presets by name, then "default"; empty without a preset. */
  toolsetChoices: string[];
};

/** The composer's toolset selector: what it shows, what it offers and what a
 *  pick does. Absent while the configuration has no preset. */
export type ToolsetControl = {
  value: string;
  choices: string[];
  onChange: (name: string) => void;
};

export const PERMISSION_MODES = ["ask", "accept_edits", "bypass"] as const;

function str(v: unknown): string {
  return typeof v === "string" ? v.trim() : "";
}

/** parseSessionSettings reads a snapshot off a JSON value; null when it is not one. */
export function parseSessionSettings(raw: unknown): SessionSettings | null {
  if (!raw || typeof raw !== "object") {
    return null;
  }
  const o = raw as Record<string, unknown>;
  const sessionId = str(o.sessionId);
  if (!sessionId) {
    return null;
  }
  const overrides = Array.isArray(o.overrides)
    ? o.overrides
        .map((r) => r as Record<string, unknown>)
        .filter((r) => r && str(r.setting) && str(r.value))
        .map((r) => ({
          setting: str(r.setting),
          value: str(r.value),
          turnsLeft: typeof r.turnsLeft === "number" ? r.turnsLeft : 0,
          active: r.active === true,
        }))
    : [];
  return {
    sessionId,
    version: typeof o.version === "number" ? o.version : 0,
    model: str(o.model),
    reasoning: str(o.reasoning),
    reasoningChoices: Array.isArray(o.reasoningChoices)
      ? o.reasoningChoices.filter((v): v is string => typeof v === "string")
      : [],
    mode: str(o.mode) || "agent",
    permissionMode: str(o.permissionMode) || "ask",
    configuredPermissionMode: str(o.configuredPermissionMode) || "ask",
    overrides,
    toolset: str(o.toolset),
    toolsetChoices: Array.isArray(o.toolsetChoices)
      ? o.toolsetChoices.filter((v): v is string => typeof v === "string")
      : [],
  };
}

/**
 * toolsetsOfInfo reads the toolsets[] presets off an answer of
 * `GET /foxxycode/info`: what a start screen, which has no session snapshot,
 * offers. Empty for a server that names none, an older one included.
 */
export function toolsetsOfInfo(raw: unknown): string[] {
  if (!raw || typeof raw !== "object") {
    return [];
  }
  const list = (raw as Record<string, unknown>).toolsets;
  return Array.isArray(list)
    ? list.filter((v): v is string => typeof v === "string" && v.trim() !== "")
    : [];
}

/**
 * permissionModeOfInfo reads the permission mode a new session starts under
 * off an answer of `GET /foxxycode/info` (`permissionMode`: the mode chosen last
 * on any surface, the same value a snapshot names as
 * `configuredPermissionMode`). The start screen has no session and so no
 * snapshot; this is how it knows which mode its first turn will run under.
 * Null when the answer names no mode this page knows - a server from before
 * the field, a relay's own page, an error - and never a guess, because a mode
 * picked on the start screen is compared with it before it is left out of the
 * first message.
 */
export function permissionModeOfInfo(raw: unknown): string | null {
  if (!raw || typeof raw !== "object") {
    return null;
  }
  const mode = str((raw as Record<string, unknown>).permissionMode);
  return (PERMISSION_MODES as readonly string[]).includes(mode) ? mode : null;
}

/** The payload of `event: session_settings`. */
export type SessionSettingsEvent = {
  sessionId: string;
  settings: SessionSettings;
  notice: string;
  source: string;
};

/** sessionSettingsEventOf parses the data of an `event: session_settings` frame. */
export function sessionSettingsEventOf(
  data: string,
): SessionSettingsEvent | null {
  try {
    const parsed = JSON.parse(data) as Record<string, unknown>;
    // The events stream wraps the snapshot; the turn stream carries the ACP
    // update, whose snapshot sits under the same key.
    const settings = parseSessionSettings(parsed.settings);
    if (!settings) {
      return null;
    }
    return {
      sessionId: str(parsed.sessionId) || settings.sessionId,
      settings,
      notice: str(parsed.notice),
      source: str(parsed.source),
    };
  } catch {
    return null;
  }
}

/**
 * isNewerSettings reports whether next should replace what a view holds: the
 * same session and a higher version. The same change reaches a tab down two
 * connections, and a snapshot a request answered can arrive after the event
 * of a later change.
 */
export function isNewerSettings(
  heldVersion: number,
  viewedSessionId: string,
  next: SessionSettings,
): boolean {
  if (!viewedSessionId || next.sessionId !== viewedSessionId) {
    return false;
  }
  return next.version > heldVersion;
}

/**
 * The field group of the composer selection a write of this tab guards.
 * `"mode"` is the profile; `"selection"` is the model/reasoning pair - one
 * group because a snapshot applies them together, and a model change moves
 * the effective level with it.
 */
export type SelectionField = "mode" | "selection";

/** The selection a held-back snapshot carried, replayed when writes settle. */
export type SelectionRow = {
  version: number;
  mode: string;
  model: string;
  reasoning: string;
  choices?: string[];
};

/**
 * SelectionGuard keeps the composer's selection - Mode, Model, Reasoning -
 * still while a pick of this tab is being written to its session. A settings
 * snapshot that races with the write still carries the value of before the
 * pick, and mirroring it would silently undo what the chip already shows; the
 * write's own answer, which always comes later, is the truth it must not
 * preempt. So the snapshot's fields are held back instead, and replayed when
 * the last write of their group settles - a change the server settled after
 * the pick outranks the pick and must not be version-consumed into silence.
 */
export class SelectionGuard {
  /** In-flight writes per session and field group. */
  private readonly writes = new Map<
    string,
    Partial<Record<SelectionField, { count: number; restore: () => void }>>
  >();
  /** The newest held-back row per session and field group. */
  private readonly held = new Map<
    string,
    Partial<Record<SelectionField, SelectionRow>>
  >();

  /** How many writes of the group are in flight for the session. */
  inFlight(sessionId: string, field: SelectionField): number {
    return this.writes.get(sessionId)?.[field]?.count ?? 0;
  }

  /** A write started. Keep the latest local pick in case the chat is reopened. */
  start(sessionId: string, field: SelectionField, restore: () => void): void {
    const w = this.writes.get(sessionId) ?? {};
    w[field] = { count: (w[field]?.count ?? 0) + 1, restore };
    this.writes.set(sessionId, w);
  }

  restorePending(sessionId: string): void {
    const w = this.writes.get(sessionId);
    w?.mode?.restore();
    w?.selection?.restore();
  }

  /**
   * Holds a snapshot's row back while a write of the group is in flight,
   * keeping the newest by version: the replay is the latest truth the server
   * published, not the first row that raced.
   */
  suppress(sessionId: string, field: SelectionField, row: SelectionRow): void {
    const held = this.held.get(sessionId) ?? {};
    const prev = held[field];
    if (!prev || row.version > prev.version) {
      held[field] = row;
      this.held.set(sessionId, held);
    }
  }

  /**
   * A write of the group settled. When it was the group's last writer,
   * returns the newest row held back for it - replayed exactly once - and
   * null otherwise.
   */
  settle(sessionId: string, field: SelectionField): SelectionRow | null {
    const w = this.writes.get(sessionId);
    const write = w?.[field];
    if (!w || !write) {
      return null;
    }
    write.count -= 1;
    if (write.count > 0) {
      return null;
    }
    delete w[field];
    if (!w.mode && !w.selection) {
      this.writes.delete(sessionId);
    }
    const held = this.held.get(sessionId);
    const row = held?.[field] ?? null;
    if (held) {
      delete held[field];
      if (!held.mode && !held.selection) {
        this.held.delete(sessionId);
      }
    }
    return row;
  }

  /** Forgets a session: its write counts and held rows alike. */
  clear(sessionId: string): void {
    this.writes.delete(sessionId);
    this.held.delete(sessionId);
  }
}
