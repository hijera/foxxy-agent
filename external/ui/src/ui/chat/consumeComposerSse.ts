import type { MemoryRunEvt } from "./memoryRun";
import { backgroundWakeItem, opensTurn } from "./backgroundWake";
import {
  applyGoalTurnToItems,
  goalTurnItem,
  sessionGoalEventOf,
  type SessionGoalUpdate,
} from "./goal";
import type { MutableRefObject } from "react";
import {
  namedErrorEventMessage,
  openAIStreamErrorCode,
  openAIStreamErrorMessage,
} from "./streamError";
import { parseSSEBlocks } from "./sse";
import { normalizeTodoPlanSnapshot } from "./todoToolPreview";
import { queuedUserMessageItem } from "./queuedUserMessage";
import { sessionMessageFiles } from "./sessionMessageFiles";
import { parseToolArtifacts } from "./toolArtifacts";
import type { TokenUsage, TranscriptItem } from "./types";
import { turnProgressFromFrame, type TurnProgress } from "./turnProgress";
import type { ProviderUsage } from "./providerUsage";
import {
  sessionSettingsEventOf,
  type SessionSettingsEvent,
} from "./sessionSettings";
import { t } from "../i18n/i18n";

export type ContextUsageUpdate = {
  used: number;
  size: number;
};

type ToolCallUpdate = {
  toolCallId: string;
  title?: string;
  kind?: string;
  status?: string;
};

type ToolCallStatusUpdate = {
  toolCallId: string;
  status?: string;
  content?: Array<{ type: string; content: { type: string; text?: string } }>;
  _meta?: {
    foxxycode?: {
      toolResultPreview?: { truncated?: boolean; totalLines?: number };
      todoPlan?: unknown;
      /** Pictures the call showed the model, in the files shape of a message. */
      images?: unknown;
      /** Downloadable files a share_file tool call deliberately shared. */
      artifacts?: unknown;
    };
  };
  /** ACP uses `meta`, while Responses streams use `_meta`. */
  meta?: {
    foxxycode?: {
      artifacts?: unknown;
    };
  };
};

function toolSseShowsTruncatedPreview(u: ToolCallStatusUpdate): boolean {
  const p = u._meta?.foxxycode?.toolResultPreview;
  return !!(p && p.truncated === true);
}

function todoPlanFromToolStatus(u: ToolCallStatusUpdate) {
  return normalizeTodoPlanSnapshot(u._meta?.foxxycode?.todoPlan);
}

/** The pictures a finished call showed the model (`read` on an image file). */
function imagesFromToolStatus(u: ToolCallStatusUpdate) {
  const raw = u._meta?.foxxycode?.images;
  if (raw === undefined) return undefined;
  const images = sessionMessageFiles(raw, "");
  return images.length > 0 ? images : undefined;
}

function artifactsFromToolStatus(u: ToolCallStatusUpdate) {
  const raw = u._meta?.foxxycode?.artifacts ?? u.meta?.foxxycode?.artifacts;
  if (raw === undefined) return undefined;
  const artifacts = parseToolArtifacts(raw);
  return artifacts.length > 0 ? artifacts : undefined;
}

/**
 * Shortest gap between the first reasoning frame and the end of thinking that is
 * still a measurement rather than one flush of a non-streamed response.
 */
export const minMeasurableThinkingMs = 5;

/** Longest a queued tool row waits for an animation frame before a timer lands it. */
export const toolFlushFallbackMs = 250;

function reasoningDurationCacheKey(text: string): string {
  return text.trim().replace(/\s+/g, " ");
}

/**
 * Where a reader of a turn's stream got to, kept up to date frame by frame so
 * it survives a reader that is aborted half way. Relay frames carry their
 * sequence; a primary POST stream counts its frames instead.
 */
export type ComposerStreamCursor = {
  frames: number;
  assistantId: string;
  /** A row after the current assistant bubble makes the next text open another. */
  segmentDirty: boolean;
  segmentHasText: boolean;
  flush?: () => void;
};

export type ConsumeComposerSseParams = {
  reader: ReadableStreamDefaultReader<Uint8Array>;
  dec: TextDecoder;
  carry: { buf: string };
  assistantId: string;
  /** Resumes in this cursor's open assistant bubble once frames were read. */
  cursor?: ComposerStreamCursor;
  applyStreamItems: (fn: (prev: TranscriptItem[]) => TranscriptItem[]) => void;
  setTokenUsage: (u: TokenUsage | null) => void;
  setContextUsage: (u: ContextUsageUpdate) => void;
  tokenBaselineRef: MutableRefObject<{
    input: number;
    output: number;
    total: number;
  }>;
  reasoningDurationMsByContentRef: MutableRefObject<Map<string, number>>;
  newId: (prefix: string) => string;
  /** FoxxyCode extension. The memory subagent run of the turn (`event: memory_run`). */
  applyMemoryRunToItems: (
    prev: TranscriptItem[],
    e: MemoryRunEvt,
  ) => TranscriptItem[];
  /** FoxxyCode extension. Fired when the `question` tool blocks for answers (matches session/request_question payload shape). */
  onQuestion?: (payload: Record<string, unknown>) => void;
  /** FoxxyCode extension. Fired when a guarded tool blocks for permission (matches session/request_permission payload shape). */
  onPermission?: (payload: Record<string, unknown>) => void;
  /** FoxxyCode extension. Fired when auto-compaction summarizes older turns (CompactionUpdate payload). */
  onCompaction?: (payload: Record<string, unknown>) => void;
  /** FoxxyCode extension. Fired with the plan slug when plan_write publishes a design plan. */
  onDesignPlan?: (slug: string) => void;
  /**
   * FoxxyCode extension. Fired when a turn is held up waiting for the session's configured
   * MCP servers (**`true`**) and when they are up (**`false`**). Transient status only — the
   * backend sends nothing at all once the servers are connected.
   */
  onMcpConnecting?: (connecting: boolean) => void;
  /**
   * FoxxyCode extension. Fired when a turn is parked between two attempts at the same
   * model call because the provider produced no output at all (**`true`**), and when the
   * next attempt starts (**`false`**). Transient status only — a call that answers sends
   * nothing at all.
   */
  onLlmRetrying?: (retrying: boolean) => void;
  /** FoxxyCode extension. The provider account snapshot when the turn stream carries one (`event: provider_usage`). */
  onProviderUsage?: (usage: ProviderUsage) => void;
  /**
   * FoxxyCode extension. Fired when the backend switched the session profile on
   * its own — a plan run, or the model calling `plan_exit`. Without it the
   * composer keeps the pill the user last picked and the next turn posts a
   * profile the session has already left.
   */
  onModeChanged?: (mode: string) => void;
  /** FoxxyCode extension. What the session message queue holds now (`event: message_queue`). */
  onMessageQueue?: (queue: QueuedMessageSnapshot) => void;
  /** FoxxyCode extension. The session's settings changed during this turn - a
   *  command, the permission dialog, the model's own switch
   *  (`event: session_settings`). */
  onSessionSettings?: (event: SessionSettingsEvent) => void;
  /** FoxxyCode extension. The session's goal changed during this turn - set,
   *  checked, continued, paused, cleared (`event: session_goal`). */
  onSessionGoal?: (update: SessionGoalUpdate) => void;
  /** FoxxyCode extension. The running turn's clock and generated tokens (`event: turn_progress`). */
  onTurnProgress?: (progress: TurnProgress) => void;
  /** FoxxyCode extension. The input was only settings commands: no turn ran and
   *  nothing of the exchange is in the history (`foxxycode_meta` carries
   *  `settings_only`); the selectors show the change. */
  onSettingsOnly?: () => void;
};

/** One follow-up still waiting for the running turn to read it. */
export type QueuedMessageEvt = { id: string; text: string; createdAt?: string };

/** A whole queue plus the version that orders it against other deliveries. */
export type QueuedMessageSnapshot = {
  messages: QueuedMessageEvt[];
  version: number;
};

/** Profile id of a `event: mode` payload (ACP `current_mode_update`), or "". */
export function sessionModeFromEvent(data: string): string {
  try {
    const payload = JSON.parse(data) as { currentModeId?: unknown };
    return typeof payload.currentModeId === "string"
      ? payload.currentModeId.trim()
      : "";
  } catch {
    return "";
  }
}

const PLAN_META_SLUG = "foxxycode.dev/planSlug";
const PLAN_META_KIND = "foxxycode.dev/planKind";

/**
 * Slug of a design-plan `event: plan` payload, or "" for todo-list plan updates.
 * Both kinds share the ACP PlanUpdate shape; only design plans carry the _meta pair.
 */
function designPlanSlugFromEvent(data: string): string {
  let payload: unknown;
  try {
    payload = JSON.parse(data);
  } catch {
    return "";
  }
  if (!payload || typeof payload !== "object") return "";
  const meta = (payload as { _meta?: unknown })._meta;
  if (!meta || typeof meta !== "object") return "";
  const m = meta as Record<string, unknown>;
  if (m[PLAN_META_KIND] !== "design") return "";
  const slug = m[PLAN_META_SLUG];
  return typeof slug === "string" ? slug.trim() : "";
}

export type ConsumeComposerSseResult = {
  streamErrorMessage: string | null;
  /** Machine-readable `error.code` of the frame that ended the stream, when it carried one. */
  streamErrorCode: string | null;
  /** Sequence of the last relay frame consumed, for resuming after a dropped connection. */
  lastEventId: string;
  /** True when the relay reported it had already dropped frames this client never saw. */
  desynced: boolean;
  /**
   * True when the reader closed before the terminating `[DONE]` and without a
   * reported stream error — i.e. the connection was cut mid-turn (e.g. the
   * embedded browser throttled/aborted the fetch in the background). The turn
   * is likely still running server-side, so the caller should re-attach.
   */
  endedWithoutDone: boolean;
  /**
   * Id of the assistant bubble that is live when the stream ends. A turn can span
   * several bubbles (text, action, more text), so callers that reconcile the final
   * answer must patch this one rather than the id they passed in.
   */
  finalAssistantId: string;
  flushToolQueue: () => void;
  finishThinking: () => void;
  ensureAssistant: (
    patch?: Partial<Extract<TranscriptItem, { type: "assistant_message" }>>,
  ) => void;
};

export async function consumeComposerSseReader(
  p: ConsumeComposerSseParams,
): Promise<ConsumeComposerSseResult> {
  const {
    reader,
    dec,
    carry,
    assistantId,
    applyStreamItems,
    setTokenUsage,
    setContextUsage,
    tokenBaselineRef,
    reasoningDurationMsByContentRef,
    newId,
    applyMemoryRunToItems,
    onQuestion,
    onPermission,
    onCompaction,
    onMcpConnecting,
    onLlmRetrying,
    onDesignPlan,
    onProviderUsage,
    onModeChanged,
    onMessageQueue,
    onSessionSettings,
    onSessionGoal,
    onTurnProgress,
    onSettingsOnly,
    cursor,
  } = p;

  // Chronological transcript model: tool_call rows are appended in arrival
  // order, and the assistant bubble "rotates" — once a tool call, a wake
  // row or a queued user row lands after the bubble has text, the next
  // delta starts a fresh bubble below that row.
  // Reasoning stays attached to the answer it belongs to instead of splitting
  // the answer's text around a late reasoning delta.
  const resuming = !!cursor && cursor.frames > 0;
  let currentAssistantId = resuming ? cursor.assistantId : assistantId;
  let currentAssistantHasContent = resuming ? cursor.segmentHasText : false;
  let pendingBubbleRotation = resuming ? cursor.segmentDirty : false;

  /**
   * Rows that close the bubble they land after: a tool call, a wake, a
   * goal turn, a queued follow-up. Everything else — reasoning, a plan card pinned to
   * the turn's end — is filed under the bubble it belongs to.
   */
  const rowRotatesAssistantBubble = (type: TranscriptItem["type"]) =>
    type === "tool_call" ||
    type === "user_message" ||
    type === "goal_turn" ||
    type === "background_wake";

  /**
   * The bubble of a turn this stream resumed — a mid-turn reconnect, a
   * reloaded page — already stands in the transcript, under the id the
   * previous reader gave it. It is adopted before the next delta decides
   * where to land, or the answer splits around the late reasoning row the
   * way a second bubble always splits it, and only the transcript reload
   * that merges the persisted message repairs it. Once only: a bubble this
   * reader rotated away from must not be re-adopted just because the new
   * one has not been created yet. applyStreamItems runs its fn synchronously
   * (App.applyStreamItemsForSession), so the state taken here is in effect
   * for the calls that follow.
   */
  let resumeAdopted = false;
  const adoptResumedAssistant = (prev: TranscriptItem[]): TranscriptItem[] => {
    if (resumeAdopted) return prev;
    if (
      prev.some(
        (it) => it.type === "assistant_message" && it.id === currentAssistantId,
      )
    ) {
      resumeAdopted = true;
      return prev;
    }
    // The open bubble of the turn still running: the last assistant row
    // below the last row that opens a turn. opensTurn is the one definition
    // of that row (a message typed, a wake, a goal turn): the walk used to
    // spell the set out itself, and the goal row its copy did not know about
    // sent the answer into the previous turn's leftover empty bubble.
    let turnStart = -1;
    for (let i = prev.length - 1; i >= 0; i--) {
      if (opensTurn(prev[i])) {
        turnStart = i;
        break;
      }
    }
    // Nothing opens a turn yet: the transcript this delta arrived against is
    // not the one the turn runs in, because the read that fills it is still
    // on its way. The walk is worth repeating once it lands, so the adoption
    // stays unspent rather than being spent on a list that could not decide.
    if (turnStart < 0) return prev;
    resumeAdopted = true;
    for (let i = prev.length - 1; i > turnStart; i--) {
      const it = prev[i];
      if (!it || it.type !== "assistant_message") continue;
      currentAssistantId = it.id;
      currentAssistantHasContent = it.content.length > 0;
      // Rows landed after the bubble while no reader was watching; the
      // next text starts below them, as it would have live.
      pendingBubbleRotation =
        currentAssistantHasContent &&
        prev.slice(i + 1).some((r) => rowRotatesAssistantBubble(r.type));
      if (pendingBubbleRotation || it.streaming) return prev;
      const next = [...prev];
      next[i] = { ...it, streaming: true };
      return next;
    }
    return prev;
  };

  const toolQueue: Array<
    Partial<Extract<TranscriptItem, { type: "tool_call" }>> & {
      toolCallId: string;
    }
  > = [];
  let raf = 0;
  let flushTimer = 0;
  const flushToolQueue = () => {
    raf = 0;
    if (flushTimer) {
      window.clearTimeout(flushTimer);
      flushTimer = 0;
    }
    if (toolQueue.length === 0) return;
    const pending = toolQueue.splice(0, toolQueue.length);
    applyStreamItems((prev) => {
      let next = prev;
      for (const upd of pending) {
        const idx = next.findIndex(
          (x) => x.type === "tool_call" && x.toolCallId === upd.toolCallId,
        );
        if (idx < 0) {
          const itBase: Extract<TranscriptItem, { type: "tool_call" }> = {
            id: newId("t"),
            type: "tool_call",
            toolCallId: upd.toolCallId,
            status: (upd.status as any) || "pending",
          };
          const it: Extract<TranscriptItem, { type: "tool_call" }> = {
            ...itBase,
          };
          if (upd.title !== undefined) it.title = upd.title;
          if (upd.kind !== undefined) it.kind = upd.kind;
          if (upd.argsText !== undefined) it.argsText = upd.argsText;
          if (upd.resultText !== undefined) it.resultText = upd.resultText;
          if (upd.resultWasTruncated !== undefined)
            it.resultWasTruncated = upd.resultWasTruncated;
          if (upd.fullResultText !== undefined)
            it.fullResultText = upd.fullResultText;
          if (upd.todoPlan !== undefined) it.todoPlan = upd.todoPlan;
          if (upd.images !== undefined) it.images = upd.images;
          if (upd.artifacts !== undefined) it.artifacts = upd.artifacts;
          if (upd.startedAtMs !== undefined) it.startedAtMs = upd.startedAtMs;
          if (upd.finishedAtMs !== undefined)
            it.finishedAtMs = upd.finishedAtMs;
          if (upd.durationMs !== undefined) it.durationMs = upd.durationMs;
          // Append in arrival order; the assistant bubble rotates instead of
          // staying pinned below every tool row.
          next = [...next, it];
          continue;
        }
        const arr = next === prev ? [...next] : next;
        const cur = arr[idx] as Extract<TranscriptItem, { type: "tool_call" }>;
        // The same call can be announced when its name arrives and again
        // when its arguments are complete. Keep the first announcement's time.
        const nextStarted = cur.startedAtMs ?? upd.startedAtMs;
        const nextFinished =
          upd.finishedAtMs !== undefined ? upd.finishedAtMs : cur.finishedAtMs;
        const nextDuration =
          upd.durationMs !== undefined
            ? upd.durationMs
            : nextStarted && nextFinished
              ? Math.max(0, nextFinished - nextStarted)
              : cur.durationMs;
        const merged: Extract<TranscriptItem, { type: "tool_call" }> = {
          ...cur,
          status: (upd.status as any) || cur.status,
        };
        if (nextStarted !== undefined) merged.startedAtMs = nextStarted;
        if (nextFinished !== undefined) merged.finishedAtMs = nextFinished;
        if (nextDuration !== undefined) merged.durationMs = nextDuration;
        if (upd.title !== undefined) merged.title = upd.title;
        if (upd.kind !== undefined) merged.kind = upd.kind;
        if (upd.argsText !== undefined) merged.argsText = upd.argsText;
        if (upd.resultText !== undefined) merged.resultText = upd.resultText;
        if (upd.resultWasTruncated !== undefined)
          merged.resultWasTruncated = upd.resultWasTruncated;
        if (upd.fullResultText !== undefined)
          merged.fullResultText = upd.fullResultText;
        if (upd.todoPlan !== undefined) merged.todoPlan = upd.todoPlan;
        if (upd.images !== undefined) merged.images = upd.images;
        if (upd.artifacts !== undefined) merged.artifacts = upd.artifacts;
        arr[idx] = merged;
        next = arr;
      }
      return next;
    });
  };
  // A frame batches a burst of tool updates into one render. A tab that gets no
  // frames - hidden, or a window the browser treats as occluded - would hold the
  // rows back indefinitely, so a timer lands them regardless.
  const scheduleToolFlush = () => {
    if (raf || flushTimer) return;
    raf = window.requestAnimationFrame(flushToolQueue);
    flushTimer = window.setTimeout(flushToolQueue, toolFlushFallbackMs);
  };

  const ensureAssistant = (
    patch?: Partial<Extract<TranscriptItem, { type: "assistant_message" }>>,
  ) => {
    applyStreamItems((prev) => {
      const idx = prev.findIndex(
        (x) => x.type === "assistant_message" && x.id === currentAssistantId,
      );
      if (idx < 0) {
        const base: Extract<TranscriptItem, { type: "assistant_message" }> = {
          id: currentAssistantId,
          type: "assistant_message",
          content: "",
          streaming: true,
        };
        return [...prev, { ...base, ...(patch || {}) }];
      }
      if (!patch) return prev;
      const next = [...prev];
      const cur = next[idx] as Extract<
        TranscriptItem,
        { type: "assistant_message" }
      >;
      next[idx] = { ...cur, ...patch };
      return next;
    });
  };

  /**
   * Records that a row was appended after the current bubble. Rotation is lazy:
   * the new bubble is only created once more text actually arrives, so a turn
   * ending on a tool call leaves no empty bubble.
   */
  const markRowAppendedAfterAssistant = () => {
    if (currentAssistantHasContent) pendingBubbleRotation = true;
  };

  /**
   * A follow-up from the message queue, read by the agent between two steps.
   * What is still pending lands above it first - tool rows waiting for a frame,
   * an open thinking row - and the answer to it starts a bubble of its own below.
   */
  const appendQueuedUserMessage = (
    item: Extract<TranscriptItem, { type: "user_message" }>,
  ) => {
    if (toolQueue.length > 0) flushToolQueue();
    finishThinking();
    applyStreamItems((prev) => [...prev, { ...item, queued: true }]);
    markRowAppendedAfterAssistant();
  };

  /** Starts a fresh bubble below the last appended row when one is pending. */
  const beginAssistantChunk = () => {
    if (!pendingBubbleRotation) return;
    const closing = currentAssistantId;
    applyStreamItems((prev) =>
      prev.map((it) =>
        it.type === "assistant_message" && it.id === closing
          ? { ...it, streaming: false }
          : it,
      ),
    );
    currentAssistantId = newId("a");
    currentAssistantHasContent = false;
    pendingBubbleRotation = false;
  };

  /**
   * Whitespace that would be the first thing in a segment is held back until
   * text follows it. A model calling several tools in one answer puts "\n\n"
   * between the calls, and opening a bubble for that alone left an empty,
   * zero-height row between the tool rows that still took the column's gap.
   */
  let pendingWhitespace = "";

  const countFrame = (id: string) => {
    if (!cursor) return;
    const seq = id ? Number(id) : NaN;
    cursor.frames = Number.isInteger(seq) && seq > 0 ? seq : cursor.frames + 1;
  };
  const syncCursor = () => {
    if (!cursor) return;
    cursor.assistantId = currentAssistantId;
    cursor.segmentDirty = pendingBubbleRotation;
    cursor.segmentHasText = currentAssistantHasContent;
  };

  /** Appends assistant text in chronological position. */
  const appendAssistantContent = (c: string) => {
    // Land any queued tool rows first so they keep their arrival position.
    if (toolQueue.length > 0) flushToolQueue();
    // Before the landing decisions below read the bubble state.
    if (!resumeAdopted) applyStreamItems(adoptResumedAssistant);
    if (
      !/\S/.test(c) &&
      (pendingBubbleRotation || !currentAssistantHasContent)
    ) {
      pendingWhitespace += c;
      return;
    }
    const text = pendingWhitespace + c;
    pendingWhitespace = "";
    beginAssistantChunk();
    ensureAssistant();
    const target = currentAssistantId;
    applyStreamItems((prev) =>
      prev.map((it) =>
        it.type === "assistant_message" && it.id === target
          ? { ...it, content: it.content + text }
          : it,
      ),
    );
    currentAssistantHasContent = true;
  };

  // When the frame being handled happened. A frame the relay replays after a
  // reload carries its age, and dating it on arrival restarted a reasoning
  // block's clock at the reload and read 0ms for a tool call whose start and end
  // were replayed in the same burst. Outside a frame it is simply now.
  let frameAt: number | null = null;
  const eventNow = () => frameAt ?? Date.now();

  let activeThinkingId: string | null = null;
  let activeThinkingStarted = 0;
  // The reasoning row the model call in flight wrote, if any: the call's
  // token_usage, which follows it, puts what its reasoning cost there.
  let callThinkingId: string | null = null;
  const appendThinking = (delta: string) => {
    const freezeAt = eventNow();
    if (!activeThinkingId) {
      activeThinkingId = newId("r");
      activeThinkingStarted = freezeAt;
      callThinkingId = activeThinkingId;
      if (toolQueue.length > 0) flushToolQueue();
    }
    const id = activeThinkingId;
    // Queued tool rows came first in the stream; they land before a new
    // reasoning row does, not after it.
    flushToolQueue();
    // Before the insert below reads the bubble state.
    if (!resumeAdopted) applyStreamItems(adoptResumedAssistant);
    applyStreamItems((prev) => {
      const known = prev.some((it) => it.type === "thinking" && it.id === id);
      const newRow: Extract<TranscriptItem, { type: "thinking" }> = {
        id,
        type: "thinking",
        status: "in_progress",
        content: "",
        startedAtMs: freezeAt,
      };
      let next = prev;
      if (!known) {
        const answerIdx = pendingBubbleRotation
          ? -1
          : prev.findIndex(
              (it) =>
                it.type === "assistant_message" && it.id === currentAssistantId,
            );
        next = [...prev];
        if (answerIdx >= 0) {
          // Hoisted above the bubble it continues: its text follows that
          // bubble's text in the stream, and the fence scan reads it there.
          next.splice(answerIdx, 0, {
            ...newRow,
            afterAssistantId: currentAssistantId,
          });
        } else {
          next.push(newRow);
        }
      }
      next = next.map((it) =>
        it.type === "thinking" && it.id === id
          ? { ...it, content: it.content + delta }
          : it,
      );
      return next;
    });
  };
  const finishThinking = () => {
    if (!activeThinkingId) return;
    const id = activeThinkingId;
    const dur = Math.max(0, eventNow() - activeThinkingStarted);
    // A model configured with stream: false delivers its reasoning and its answer
    // in the same flush, so this clock measures the gap between two frames rather
    // than how long the model thought. Below the floor there is nothing to report:
    // the row shows "-" instead of a fabricated millisecond.
    const measured = dur >= minMeasurableThinkingMs;
    applyStreamItems((prev) =>
      prev.map((it) => {
        if (it.type !== "thinking" || it.id !== id) {
          return it;
        }
        const nextIt = {
          ...it,
          status: "completed" as const,
          ...(measured ? { durationMs: dur } : {}),
        };
        const dk = reasoningDurationCacheKey(nextIt.content);
        if (measured && dk.length > 0) {
          reasoningDurationMsByContentRef.current.set(dk, dur);
        }
        return nextIt;
      }),
    );
    activeThinkingId = null;
  };

  let sawDone = false;
  let streamErrorMessage: string | null = null;
  let streamErrorCode: string | null = null;
  let lastEventId = "";
  let desynced = false;
  let streamHalted = false;
  if (cursor) {
    cursor.flush = () => {
      flushToolQueue();
      syncCursor();
    };
  }
  /**
   * One frame of the stream, whether it came out of a read or was left
   * in the tail buffer without its blank line - the shape a reconnect
   * replay leaves behind. One handler for both loops: the tail used to
   * hold a shorter copy of the dispatch and silently dropped every event
   * type it had no branch for (usage_update, token_usage, compaction,
   * llm_retry, mcp_phase, turn_progress, provider_usage, ...).
   *
   * The upstream reader keeps that second, shorter dispatch and
   * still resets a tool row's start time on every update frame. Both are
   * deliberate here: a port of this file must keep them, as the regression
   * tests in consumeComposerSseOrder.test.ts pin them.
   */
  const handleStreamFrame = async (
    ev: ReturnType<typeof parseSSEBlocks>[number],
  ): Promise<"continue" | "break"> => {
    countFrame(ev.id);
    frameAt = typeof ev.ageMs === "number" ? Date.now() - ev.ageMs : null;
    if (ev.id) {
      lastEventId = ev.id;
    }
    if (ev.data === "[DONE]") {
      sawDone = true;
      return "break";
    }

    // The relay trimmed frames this client never received, so what follows would
    // render with a hole in it. Reporting it lets the caller reload the transcript.
    if (ev.event === "desync") {
      desynced = true;
      return "continue";
    }

    // A failed turn - and the relay's "there is nothing to watch" answer -
    // arrives as a NAMED error event, so it never reaches the unnamed-data
    // branch below. Left unhandled, the reader just keeps looping.
    if (ev.event === "error") {
      let parsed: unknown;
      try {
        parsed = JSON.parse(ev.data);
      } catch {
        return "continue";
      }
      streamErrorMessage =
        namedErrorEventMessage(parsed) ?? t("app.requestFailed");
      streamErrorCode = openAIStreamErrorCode(parsed);
      streamHalted = true;
      try {
        await reader.cancel();
      } catch {
        // ignore
      }
      return "break";
    }

    if (!ev.event) {
      let delta: unknown;
      try {
        delta = JSON.parse(ev.data);
      } catch {
        return "continue";
      }
      const sseErr = openAIStreamErrorMessage(delta);
      if (sseErr) {
        streamErrorMessage = sseErr;
        streamErrorCode = openAIStreamErrorCode(delta);
        streamHalted = true;
        try {
          await reader.cancel();
        } catch {
          // ignore
        }
        return "break";
      }
      const d = delta as {
        choices?: Array<{
          delta?: { content?: unknown; reasoning_content?: unknown };
        }>;
      };
      try {
        const contentDelta = d.choices?.[0]?.delta?.content;
        const c = typeof contentDelta === "string" ? contentDelta : "";
        const rRaw = d.choices?.[0]?.delta?.reasoning_content || "";
        const r = typeof rRaw === "string" ? rRaw : "";
        if (r) {
          appendThinking(r);
        }
        if (c) {
          if (/\S/.test(c)) {
            finishThinking();
          }
          appendAssistantContent(c);
        }
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "token_usage") {
      const thinkingId = callThinkingId;
      callThinkingId = null;
      try {
        const u = JSON.parse(ev.data) as TokenUsage;
        const merged: TokenUsage = {
          inputTokens: tokenBaselineRef.current.input + (u.inputTokens || 0),
          outputTokens: tokenBaselineRef.current.output + (u.outputTokens || 0),
          totalTokens: tokenBaselineRef.current.total + (u.totalTokens || 0),
        };
        setTokenUsage(merged);
        const reasoningTokens = Number(u.reasoningTokens);
        if (
          thinkingId &&
          Number.isFinite(reasoningTokens) &&
          reasoningTokens > 0
        ) {
          applyStreamItems((prev) =>
            prev.map((it) =>
              it.type === "thinking" && it.id === thinkingId
                ? { ...it, reasoningTokens: Math.floor(reasoningTokens) }
                : it,
            ),
          );
        }
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "foxxycode_meta") {
      try {
        const raw = JSON.parse(ev.data) as {
          metadata?: { settings_only?: unknown };
        };
        if (String(raw.metadata?.settings_only) === "true") {
          onSettingsOnly?.();
        }
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "turn_progress") {
      try {
        const progress = turnProgressFromFrame(
          JSON.parse(ev.data),
          ev.ageMs,
          Date.now(),
        );
        if (progress) {
          onTurnProgress?.(progress);
        }
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "usage_update") {
      try {
        const raw = JSON.parse(ev.data) as ContextUsageUpdate;
        const used = Number(raw.used);
        const size = Number(raw.size);
        if (
          Number.isFinite(used) &&
          used >= 0 &&
          Number.isFinite(size) &&
          size > 0
        ) {
          setContextUsage({ used, size });
        }
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "mode") {
      const modeId = sessionModeFromEvent(ev.data);
      if (modeId) {
        onModeChanged?.(modeId);
      }
      return "continue";
    }

    if (ev.event === "mcp_phase") {
      try {
        const payload = JSON.parse(ev.data) as { phase?: string };
        onMcpConnecting?.(payload.phase === "connecting");
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "llm_retry") {
      try {
        const payload = JSON.parse(ev.data) as { phase?: string };
        // "waiting" is a pause before replaying a call that delivered
        // nothing; "continuing" is a turn parked behind a half-written
        // answer. Both mean nothing is arriving, which is what the status
        // line reports - and the second is the one the operator sees most,
        // because the bubble stays on screen through it.
        //
        // Only "resumed" takes the label away. "retrying" says the next
        // attempt went out, not that anything came back, and an attempt can
        // hang for its whole request timeout - clearing on it made the label
        // blink out while the turn was still parked.
        if (payload.phase === "resumed") {
          onLlmRetrying?.(false);
        } else if (
          payload.phase === "waiting" ||
          payload.phase === "continuing"
        ) {
          onLlmRetrying?.(true);
        }
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "provider_usage") {
      // Reserved on this stream today (the events stream carries the
      // snapshot between turns); a frame that does arrive is applied.
      try {
        const raw = JSON.parse(ev.data) as ProviderUsage;
        if (raw && typeof raw.provider === "string") {
          onProviderUsage?.(raw);
        }
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "compaction") {
      try {
        const payload = JSON.parse(ev.data) as Record<string, unknown>;
        onCompaction?.(payload);
      } catch {
        // ignore
      }
      return "continue";
    }

    // A supervisor-started goal turn opens with its own compact row,
    // before anything the turn says and in place of the command prompt.
    if (ev.event === "goal_turn") {
      const goalRow = goalTurnItem(
        ev.data,
        newId("goal"),
        new Date(eventNow()).toISOString(),
      );
      if (goalRow) {
        flushToolQueue();
        finishThinking();
        applyStreamItems((prev) => applyGoalTurnToItems(prev, goalRow));
        markRowAppendedAfterAssistant();
      }
      return "continue";
    }

    if (ev.event === "plan") {
      const slug = designPlanSlugFromEvent(ev.data);
      if (slug) {
        onDesignPlan?.(slug);
      }
      return "continue";
    }

    // A turn nobody typed opens with the wake: an item that shows
    // nothing but opens the turn where the user's message would stand,
    // before anything the turn says.
    if (ev.event === "background_wake") {
      const wake = backgroundWakeItem(
        ev.data,
        newId("wake"),
        new Date(eventNow()).toISOString(),
      );
      if (wake) {
        applyStreamItems((prev) => [...prev, wake]);
        markRowAppendedAfterAssistant();
      }
      return "continue";
    }

    // A queued follow-up the agent has just read enters the conversation
    // here, where it was read - not at the end, where a transcript reload
    // would otherwise be the first place it appears.
    if (ev.event === "user_message") {
      const item = queuedUserMessageItem(
        ev.data,
        newId("u"),
        new Date(eventNow()).toISOString(),
      );
      if (item) {
        appendQueuedUserMessage(item);
      }
      return "continue";
    }

    if (ev.event === "session_goal") {
      const parsed = sessionGoalEventOf(ev.data);
      if (parsed) {
        onSessionGoal?.(parsed);
      }
      return "continue";
    }

    if (ev.event === "session_settings") {
      const parsed = sessionSettingsEventOf(ev.data);
      if (parsed) {
        onSessionSettings?.(parsed);
      }
      return "continue";
    }

    if (ev.event === "message_queue") {
      try {
        const raw = JSON.parse(ev.data) as {
          messages?: unknown;
          version?: unknown;
        };
        const rows = Array.isArray(raw.messages) ? raw.messages : [];
        onMessageQueue?.({
          messages: rows
            .map((r) => r as QueuedMessageEvt)
            .filter(
              (r) =>
                r && typeof r.id === "string" && typeof r.text === "string",
            ),
          version: typeof raw.version === "number" ? raw.version : 0,
        });
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "memory_run") {
      try {
        const raw = JSON.parse(ev.data) as MemoryRunEvt;
        applyStreamItems((prev) =>
          applyMemoryRunToItems(prev, {
            status: String(raw.status || ""),
            ...(raw.taskId ? { taskId: String(raw.taskId) } : {}),
            ...(raw.childSessionId
              ? { childSessionId: String(raw.childSessionId) }
              : {}),
            ...(raw.taskStatus ? { taskStatus: String(raw.taskStatus) } : {}),
            ...(typeof raw.durationMs === "number"
              ? { durationMs: raw.durationMs }
              : {}),
            ...(typeof raw.delivered === "boolean"
              ? { delivered: raw.delivered }
              : {}),
            ...(raw.reason ? { reason: String(raw.reason) } : {}),
          }),
        );
      } catch {
        // ignore
      }
      return "continue";
    }
    if (ev.event === "permission") {
      try {
        // tool_call rows are batched to the next animation frame. A
        // permission event for that tool can arrive in the same SSE
        // chunk, so publish the queued tool first and give the prompt a
        // real transcript anchor.
        flushToolQueue();
        const raw = JSON.parse(ev.data) as Record<string, unknown>;
        onPermission?.(raw);
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "question") {
      try {
        flushToolQueue();
        const raw = JSON.parse(ev.data) as Record<string, unknown>;
        onQuestion?.(raw);
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "tool_call") {
      try {
        finishThinking();
        // New action row: later assistant text starts a new bubble below it.
        markRowAppendedAfterAssistant();
        const t = JSON.parse(ev.data) as ToolCallUpdate;
        const now = eventNow();
        const patch: Partial<Extract<TranscriptItem, { type: "tool_call" }>> & {
          toolCallId: string;
        } = {
          toolCallId: t.toolCallId,
          status: (t.status as any) || "pending",
          startedAtMs: now,
        };
        if (t.title !== undefined) patch.title = t.title;
        if (t.kind !== undefined) patch.kind = t.kind;
        toolQueue.push(patch);
        scheduleToolFlush();
      } catch {
        // ignore
      }
      return "continue";
    }

    if (ev.event === "tool_call_update") {
      try {
        const u = JSON.parse(ev.data) as ToolCallStatusUpdate;
        const status = (u.status as any) || "in_progress";
        const text0 = u.content?.[0]?.content?.text || "";
        const now = eventNow();
        if (status === "in_progress" && text0) {
          // Streamed arguments. The row's start stays the tool_call
          // frame's: an update that carried startedAtMs would slide the
          // clock on every args frame and on every replay of one.
          toolQueue.push({
            toolCallId: u.toolCallId,
            status,
            argsText: text0,
          });
          scheduleToolFlush();
        } else if (
          (status === "completed" ||
            status === "failed" ||
            status === "cancelled") &&
          text0
        ) {
          const trunc = toolSseShowsTruncatedPreview(u);
          const todoPlan = todoPlanFromToolStatus(u);
          const images = imagesFromToolStatus(u);
          const artifacts = artifactsFromToolStatus(u);
          toolQueue.push({
            toolCallId: u.toolCallId,
            status,
            resultText: text0,
            finishedAtMs: now,
            ...(trunc ? { resultWasTruncated: true as const } : {}),
            ...(todoPlan !== undefined ? { todoPlan } : {}),
            ...(images !== undefined ? { images } : {}),
            ...(artifacts !== undefined ? { artifacts } : {}),
          });
          scheduleToolFlush();
        } else {
          if (
            status === "completed" ||
            status === "failed" ||
            status === "cancelled"
          ) {
            const images = imagesFromToolStatus(u);
            const artifacts = artifactsFromToolStatus(u);
            toolQueue.push({
              toolCallId: u.toolCallId,
              status,
              finishedAtMs: now,
              ...(images !== undefined ? { images } : {}),
              ...(artifacts !== undefined ? { artifacts } : {}),
            });
          } else {
            // Any other update - a "pending" progress ping (streamed file
            // arguments carry _meta.foxxycode.toolInputProgress, throttled
            // to 5Hz) or a bare status change - carries no start either:
            // only the tool_call frame dates the row, or the clock slides
            // on every frame, including one a reconnect replays.
            toolQueue.push({
              toolCallId: u.toolCallId,
              status,
            });
          }
          scheduleToolFlush();
        }
      } catch {
        // ignore
      }
      return "continue";
    }
    return "continue";
  };

  while (true) {
    const step = await reader.read();
    if (step.done) {
      break;
    }
    const events = parseSSEBlocks(
      dec.decode(step.value, { stream: true }),
      carry,
    );
    for (const ev of events) {
      if ((await handleStreamFrame(ev)) === "break") break;
    }
    syncCursor();
    if (streamHalted) {
      break;
    }
    if (sawDone) {
      break;
    }
  }
  frameAt = null;
  if (sawDone) {
    try {
      await reader.cancel();
    } catch {
      // ignore
    }
  }

  if (carry.buf.trim()) {
    const tailEvents = parseSSEBlocks("\n\n", carry);
    for (const ev of tailEvents) {
      if ((await handleStreamFrame(ev)) === "break") break;
    }
  }

  const endedWithoutDone = !sawDone && !streamHalted && !streamErrorMessage;

  frameAt = null;
  return {
    streamErrorMessage,
    streamErrorCode,
    lastEventId,
    desynced,
    endedWithoutDone,
    finalAssistantId: currentAssistantId,
    flushToolQueue,
    finishThinking,
    ensureAssistant,
  };
}
