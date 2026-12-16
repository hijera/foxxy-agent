import {
  appendDeferredAssistant,
  emptyDeferredAssistant,
} from "./transcriptDeferredAssistant";
import { parseBackgroundWakeTasks } from "./backgroundWake";
import { parseGoalTurn } from "./goal";
import { pickRicherQuestionToolArgs } from "./questionPromptSessionStore";
import { sessionMessageFiles } from "./sessionMessageFiles";
import { normalizeTodoPlanSnapshot } from "./todoToolPreview";
import { pickRicherToolArgs } from "./toolCallArgs";
import { parseToolArtifacts } from "./toolArtifacts";
import {
  partialTurnAssistantItemId,
  partialTurnThinkingItemId,
  stableAssistantItemId,
  stableCompactionItemId,
  stableGoalTurnItemId,
  stablePlanDocumentItemId,
  stableThinkingItemId,
  stableToolCallItemId,
  stableUserItemId,
  stableWakeItemId,
} from "./transcriptItemIds";
import type { TranscriptWindow } from "./transcriptWindow";
import type { TranscriptItem } from "./types";
import { uiLogNoticeFeed, type RawUiLogRow } from "./uiLogNotices";

/** One row of GET /foxxycode/sessions/{id}/messages, as the server sends it. */
export type RawSessionMessage = any;

/**
 * One reasoning or content run of an assistant message, as the stream produced
 * them (`segments` on the message). The field is persisted only when the order
 * is not the plain "reasoning, then content" the flat fields already describe.
 */
type MessageSegment = { kind: "reasoning" | "content"; text: string };

function parseMessageSegments(
  m: Record<string, unknown>,
): MessageSegment[] | null {
  const raw = m.segments;
  if (!Array.isArray(raw) || raw.length === 0) return null;
  const out: MessageSegment[] = [];
  for (const entry of raw) {
    if (!entry || typeof entry !== "object") return null;
    const kind = (entry as { kind?: unknown }).kind;
    const text = (entry as { text?: unknown }).text;
    if (typeof text !== "string") return null;
    if (kind !== "reasoning" && kind !== "content") return null;
    out.push({ kind, text });
  }
  return out;
}

/** One row of GET /foxxycode/sessions/{id}/tool-calls. */
export type ToolCallListRow = {
  toolCallId: string;
  name?: string;
  kind?: string;
  status?: string;
  startedAt?: string;
  finishedAt?: string;
  argsPreview?: string;
  resultPreview?: string;
  resultPreviewTruncated?: boolean;
  planSnapshot?: unknown;
  artifacts?: unknown;
};

type ToolCallItem = Extract<TranscriptItem, { type: "tool_call" }>;

/** The reasoning tokens a stored assistant step reports, when there are any. */
function readReasoningTokens(m: RawSessionMessage): number | undefined {
  const raw = (m as { reasoning_tokens?: unknown }).reasoning_tokens;
  const n = typeof raw === "number" ? raw : Number(raw);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : undefined;
}

export function readMessageCreatedAtUTC(
  m: Record<string, unknown>,
): string | undefined {
  const raw = m.created_at ?? m.createdAt;
  if (typeof raw !== "string") {
    return undefined;
  }
  const s = raw.trim();
  return s === "" ? undefined : s;
}

export function reasoningDurationCacheKey(text: string): string {
  return text.trim().replace(/\s+/g, " ");
}

function parseRFC3339ms(s: string | undefined): number | null {
  const t = (s || "").trim();
  if (!t) return null;
  const ms = Date.parse(t);
  return Number.isFinite(ms) ? ms : null;
}

const COMPACTION_PREAMBLE = "Summary of the compacted part:";

function stripCompactionPreamble(s: string): string {
  const i = s.indexOf(COMPACTION_PREAMBLE);
  return i >= 0
    ? s.slice(i + COMPACTION_PREAMBLE.length).trimStart()
    : s.trim();
}

/**
 * Maps one page of a session's history - the whole history, the newest page
 * or an older one - into transcript rows.
 *
 * The page's window says where it sits: the turn counter starts at
 * `turnsBefore`, so the ids of prompts (`u_<turn>`) and the rows of a turn
 * are what a full read gives them, and the notice feed counts user rows from
 * `userRowsBefore`. A page that opens in the middle of a turn does not know
 * how many answers and reasoning blocks that turn had before it, so the rows
 * of that partial turn are named after their message instead
 * (`as_<turn>_m<index>`): they cannot collide with the `as_<turn>_<k>` the
 * older page gives the beginning of the same turn. Rows whose content does not
 * identify them (a compaction summary, a plan snapshot) are named after their
 * message too, so a reload keeps their React key.
 *
 * `toolIndex` maps every tool call id to its row, for `applyToolCallRows`.
 */
export function transcriptItemsFromMessages(p: {
  messages: readonly RawSessionMessage[];
  window: TranscriptWindow;
  uiLog: RawUiLogRow[] | undefined;
  newId: (prefix: string) => string;
  /** Reasoning durations seen live, keyed by `reasoningDurationCacheKey`. */
  reasoningDurations: Map<string, number>;
}): { items: TranscriptItem[]; toolIndex: Map<string, number> } {
  const next: TranscriptItem[] = [];
  // Notices are stamped with the server's count of user-role messages, so
  // every user-role row below - a compaction summary and a wake too - asks
  // the feed for the notices that end the turn before it.
  const notices = uiLogNoticeFeed(p.uiLog, p.newId, p.window.userRowsBefore);
  const toolIdx = new Map<string, number>();
  let userTurnIdx = p.window.turnsBefore;
  let thinkingInTurn = 0;
  let assistantInTurn = 0;
  // Until the page reaches a prompt, its rows continue a turn that started
  // on an older page.
  let partialTurn = p.window.offset > 0;
  const thinkingId = (abs: number, indexInMessage = 0) =>
    partialTurn
      ? partialTurnThinkingItemId(userTurnIdx, abs, indexInMessage)
      : stableThinkingItemId(userTurnIdx, thinkingInTurn++);
  const assistantId = (abs: number) =>
    partialTurn
      ? partialTurnAssistantItemId(userTurnIdx, abs)
      : stableAssistantItemId(userTurnIdx, assistantInTurn++);
  // The row of the last message when that message stops partway (`truncated`
  // on the server's row: the model's output limit cut it off)
  // and nothing was drawn after it; the assistant message right behind it goes
  // on from its last character, which is how the stream drew it, into the same
  // bubble. -1 when there is none.
  let continuableRow = -1;
  let pendingAssistant = emptyDeferredAssistant();
  let pendingAbsoluteIndex = p.window.offset;
  // Indices of hoisted reasoning rows that arrived after the pending answer's
  // text began; they take `afterAssistantId` when the bubble is pushed.
  let pendingAfterMarks: number[] = [];
  const flushAssistant = () => {
    if (!pendingAssistant.content) {
      pendingAfterMarks = [];
      return;
    }
    const id = assistantId(pendingAbsoluteIndex);
    next.push({
      id,
      type: "assistant_message",
      ...pendingAssistant,
    });
    for (const idx of pendingAfterMarks) {
      const row = next[idx];
      if (row && row.type === "thinking") {
        next[idx] = { ...row, afterAssistantId: id };
      }
    }
    pendingAfterMarks = [];
    pendingAssistant = emptyDeferredAssistant();
  };
  p.messages.forEach((m: RawSessionMessage, i: number) => {
    const abs = p.window.offset + i;
    const role = (m?.role || "").trim();
    const joinAt = continuableRow;
    continuableRow = -1;
    if (role === "user") {
      flushAssistant();
      next.push(...notices.beforeUserRow());
      // A compaction summary row is a user-role message flagged by the server;
      // render it as its own "context compacted" foldout, not a user bubble,
      // and do not count it as a real user turn.
      if ((m as Record<string, unknown>).compaction_summary === true) {
        const ccat = readMessageCreatedAtUTC(m as Record<string, unknown>);
        next.push({
          id: stableCompactionItemId(abs),
          type: "compaction",
          summary: stripCompactionPreamble(m.content || ""),
          ...(ccat ? { createdAtUtc: ccat } : {}),
        });
        return;
      }
      userTurnIdx++;
      thinkingInTurn = 0;
      assistantInTurn = 0;
      partialTurn = false;
      const cat = readMessageCreatedAtUTC(m as Record<string, unknown>);
      // Nobody typed the first message of a turn a finished background
      // task started, and nothing shows in its place: the turn reads as the
      // agent carrying on. It still opens a turn, so the ids of the turn
      // line up with the server's count of user messages for a rewind.
      const wakeTasks = parseBackgroundWakeTasks(
        (m as Record<string, unknown>).background_wake,
      );
      if (wakeTasks.length > 0) {
        next.push({
          id: stableWakeItemId(userTurnIdx),
          type: "background_wake",
          tasks: wakeTasks,
          ...(cat ? { createdAtUtc: cat } : {}),
        });
        return;
      }
      // Nobody typed the first message of a turn the session supervisor
      // started for the goal either: its content is the instruction the model
      // read, and a goal row stands in its place. It opens a turn of its own,
      // as the server counts it.
      const goalTurn = parseGoalTurn((m as Record<string, unknown>).goal_turn);
      if (goalTurn) {
        next.push({
          id: stableGoalTurnItemId(userTurnIdx),
          type: "goal_turn",
          turn: goalTurn,
          ...(cat ? { createdAtUtc: cat } : {}),
        });
        return;
      }
      const rawContent = m.content || "";
      const parsedAssets = sessionMessageFiles(
        (m as Record<string, unknown>).files,
        rawContent,
      );
      next.push({
        id: stableUserItemId(userTurnIdx),
        type: "user_message",
        content: rawContent,
        ...(m.queued === true ? { queued: true } : {}),
        ...(cat ? { createdAtUtc: cat } : {}),
        ...(parsedAssets.length > 0 ? { files: parsedAssets } : {}),
      });
      return;
    }
    if (role === "assistant") {
      // A notice the turn went on after belongs before the first message
      // stored later than it.
      next.push(
        ...notices.beforeMessageAt(
          readMessageCreatedAtUTC(m as Record<string, unknown>),
        ),
      );
      // It joins the bubble only when nothing was drawn since (a notice the turn
      // went on after is drawn between them, and says why they are two) and it
      // starts with no thinking of its own, which the stream draws as a row of
      // its own and a new bubble after it.
      const pdRaw = (m as Record<string, unknown>).plan_document;
      const reasoningTokens = readReasoningTokens(m);
      const joinsRow =
        joinAt >= 0 &&
        joinAt === next.length - 1 &&
        next[joinAt]?.type === "assistant_message" &&
        !pdRaw &&
        !(m.reasoning || "").trim() &&
        reasoningTokens === undefined;
      if (pdRaw && typeof pdRaw === "object" && !Array.isArray(pdRaw)) {
        const pd = pdRaw as Record<string, unknown>;
        const slug = String(pd.slug ?? "").trim();
        if (slug) {
          next.push({
            id: stablePlanDocumentItemId(abs),
            type: "plan_document",
            slug,
            name: String(pd.name ?? ""),
            overview: String(pd.overview ?? ""),
            content: String(pd.content ?? ""),
            body: String(pd.body ?? ""),
            expanded: false,
            ...(pd.path ? { path: String(pd.path) } : {}),
            ...(pd.discarded === true ? { discarded: true } : {}),
            ...(pd.updatedAt ? { updatedAtUtc: String(pd.updatedAt) } : {}),
          });
        }
      }
      const reasoning = (m.reasoning || "").trim();
      const content = m.content || "";
      let textRow = -1;
      if (joinsRow && content.trim() !== "") {
        const row = next[joinAt] as Extract<
          TranscriptItem,
          { type: "assistant_message" }
        >;
        next[joinAt] = { ...row, content: row.content + content };
        textRow = joinAt;
      } else if (!joinsRow) {
        const segments = parseMessageSegments(m as Record<string, unknown>);
        const contentUsable = content.trim() !== "";
        // Persisted segments retain the order of reasoning and content runs.
        const runs: Array<{ kind: "reasoning" | "content"; text: string }> =
          segments ?? [
            ...(reasoning
              ? [{ kind: "reasoning" as const, text: reasoning }]
              : []),
            ...(contentUsable
              ? [{ kind: "content" as const, text: content }]
              : []),
          ];
        if (runs.some((run) => run.kind === "reasoning" && run.text.trim())) {
          flushAssistant();
        }
        if (!reasoning && reasoningTokens !== undefined) {
          next.push({
            id: thinkingId(abs),
            type: "thinking",
            status: "completed",
            content: "",
            reasoningTokens,
          });
        }
        const acat = readMessageCreatedAtUTC(m as Record<string, unknown>);
        const durRaw = (m as { reasoning_duration_ms?: unknown })
          .reasoning_duration_ms;
        let fromApi: number | undefined;
        if (
          typeof durRaw === "number" &&
          Number.isFinite(durRaw) &&
          durRaw >= 0
        ) {
          fromApi = Math.round(durRaw);
        } else if (typeof durRaw === "string" && durRaw.trim() !== "") {
          const n = Number(durRaw);
          if (Number.isFinite(n) && n >= 0) {
            fromApi = Math.round(n);
          }
        }
        let reasoningRun = 0;
        let contentStarted = false;
        for (const run of runs) {
          if (run.kind === "content") {
            if (!contentUsable || !run.text) continue;
            if (!pendingAssistant.content) pendingAbsoluteIndex = abs;
            pendingAssistant = appendDeferredAssistant(
              pendingAssistant,
              run.text,
              acat,
            );
            contentStarted = true;
            continue;
          }
          const text = segments ? run.text : run.text.trim();
          if (!text.trim()) continue;
          const firstRun = reasoningRun === 0;
          const dk = reasoningDurationCacheKey(text);
          const cachedMs = dk ? p.reasoningDurations.get(dk) : undefined;
          const durationMs =
            firstRun && fromApi !== undefined ? fromApi : cachedMs;
          if (firstRun && fromApi !== undefined && dk.length > 0) {
            p.reasoningDurations.set(dk, fromApi);
          }
          next.push({
            id: thinkingId(abs, reasoningRun),
            type: "thinking",
            status: "completed",
            content: text,
            ...(durationMs !== undefined ? { durationMs } : {}),
            ...(firstRun && reasoningTokens !== undefined
              ? { reasoningTokens }
              : {}),
          });
          reasoningRun++;
          if (contentStarted) pendingAfterMarks.push(next.length - 1);
        }
        flushAssistant();
        if (
          contentUsable &&
          next.length > 0 &&
          next[next.length - 1]?.type === "assistant_message"
        ) {
          textRow = next.length - 1;
        }
      }
      const tcs = Array.isArray(m.tool_calls) ? m.tool_calls : [];
      if (tcs.length > 0) flushAssistant();
      for (const tc of tcs) {
        const id = tc?.id || "";
        const fn = tc?.function || {};
        const name = (fn?.name || "").trim();
        const args = fn?.arguments || "";
        if (!id) continue;
        if (toolIdx.has(id)) continue;
        const it: ToolCallItem = {
          id: stableToolCallItemId(id),
          type: "tool_call",
          toolCallId: id,
          status: "pending",
        };
        if (name) it.title = name;
        if (args) it.argsText = args;
        toolIdx.set(id, next.length);
        next.push(it);
      }
      if (m.truncated === true && textRow >= 0 && textRow === next.length - 1) {
        continuableRow = textRow;
      } else if (!content.trim() && tcs.length === 0) {
        // A step that came back with no text and no tool call is not in the
        // way, as on the server (session.FollowsTruncated): the answer after
        // it still goes on from the cut text. Thinking it drew stands between
        // them and keeps them apart, as the stream did.
        continuableRow = joinAt;
      }
      return;
    }
    if (role === "tool") {
      const id = (m.tool_call_id || "").trim();
      if (!id) return;
      // The pictures the call showed the model stay on its result; a tool
      // row's text is never read for attachment notes.
      const images = sessionMessageFiles(m.files, "");
      const artifacts = parseToolArtifacts(m.artifacts);
      const idx = toolIdx.get(id);
      if (idx === undefined) {
        const it: ToolCallItem = {
          id: stableToolCallItemId(id),
          type: "tool_call",
          toolCallId: id,
          status: "completed",
          resultText: m.content || "",
          ...(images.length > 0 ? { images } : {}),
          ...(artifacts.length > 0 ? { artifacts } : {}),
        };
        toolIdx.set(id, next.length);
        next.push(it);
        return;
      }
      const cur = next[idx] as ToolCallItem;
      next[idx] = {
        ...cur,
        status: "completed",
        resultText: m.content || "",
        ...(images.length > 0 ? { images } : {}),
        ...(artifacts.length > 0 ? { artifacts } : {}),
      };
    }
  });
  flushAssistant();
  // Notices of the last turn, and any the history no longer reaches.
  next.push(...notices.end());
  return { items: next, toolIndex: toolIdx };
}

/**
 * Enriches the tool rows of a mapped page with the persisted previews of
 * GET /foxxycode/sessions/{id}/tool-calls: the name and kind the server recorded,
 * the status, bounded argument and result previews, the todo plan a mutation
 * produced and the duration. `items` is updated in place.
 */
export function applyToolCallRows(
  items: TranscriptItem[],
  toolIndex: Map<string, number>,
  rows: readonly ToolCallListRow[],
): void {
  for (const row of rows) {
    const id = (row.toolCallId || "").trim();
    if (!id) continue;
    const idx = toolIndex.get(id);
    if (idx === undefined) continue;
    const cur = items[idx] as ToolCallItem;
    const title = (row.name || cur.title || "").trim() || undefined;
    const kind = (row.kind || cur.kind || "").trim() || undefined;
    const status = (row.status as ToolCallItem["status"]) || cur.status;
    const merged: ToolCallItem = {
      ...cur,
      status,
    };
    if (title) merged.title = title;
    if (kind) merged.kind = kind;
    if (row.argsPreview) {
      const titleLower = (title || "").trim().toLowerCase();
      const pickedArgs =
        titleLower === "question"
          ? pickRicherQuestionToolArgs(cur.argsText, row.argsPreview)
          : pickRicherToolArgs(cur.argsText, row.argsPreview);
      if (pickedArgs) merged.argsText = pickedArgs;
    }
    if (row.resultPreview) merged.resultText = row.resultPreview;
    if (row.resultPreviewTruncated === true) merged.resultWasTruncated = true;
    const todoPlan = normalizeTodoPlanSnapshot(row.planSnapshot);
    if (todoPlan !== undefined) merged.todoPlan = todoPlan;
    const artifacts = parseToolArtifacts(row.artifacts);
    if (artifacts.length > 0) merged.artifacts = artifacts;
    const st = parseRFC3339ms(row.startedAt);
    const fin = parseRFC3339ms(row.finishedAt);
    if (st != null && fin != null && fin >= st) {
      merged.durationMs = fin - st;
    }
    items[idx] = merged;
  }
}
