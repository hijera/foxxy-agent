/**
 * Delivers file mentions from editor hosts to the active composer. Each
 * selection is inserted at the caret as one draft update.
 */

type FileMentionListener = (paths: readonly string[]) => void;

const listeners = new Set<FileMentionListener>();

/**
 * Paths emitted while nothing was listening. **`installFoxxyCodeUiApi()`** runs before
 * React renders, so a drop that lands right after the tool window opens reaches the bus
 * before the composer has mounted and subscribed — without this queue it would be dropped
 * silently, which is why the first drag of a session used to do nothing.
 */
let pending: string[] = [];

/** Cap on the queue so a panel that never mounts a composer cannot grow it forever. */
export const MAX_PENDING_MENTIONS = 32;

function deliver(cb: FileMentionListener, paths: readonly string[]): void {
  try {
    cb(paths);
  } catch {
    // A broken listener must not block the others.
  }
}

/** Publishes workspace-relative paths to insert together as **`@`**-mentions. */
export function emitFileMentions(paths: readonly string[]): void {
  if (paths.length === 0) {
    return;
  }
  if (listeners.size === 0) {
    pending = [...pending, ...paths.slice(-MAX_PENDING_MENTIONS)].slice(
      -MAX_PENDING_MENTIONS,
    );
    return;
  }
  for (const cb of [...listeners]) {
    deliver(cb, paths);
  }
}

/**
 * Subscribes to mention-insert requests. Returns an unsubscribe function. The first
 * subscriber drains whatever was emitted before anyone was listening, in emission order.
 */
export function subscribeFileMentions(cb: FileMentionListener): () => void {
  listeners.add(cb);
  if (pending.length > 0) {
    const queued = pending;
    pending = [];
    deliver(cb, queued);
  }
  return () => {
    listeners.delete(cb);
  };
}
