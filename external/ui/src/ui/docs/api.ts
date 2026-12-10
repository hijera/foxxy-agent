import { localFetch } from "../env/remoteEnv";
/**
 * The documentation built into the binary (`GET /foxxycode/docs`,
 * `/foxxycode/docs/page`, `/foxxycode/docs/search`). The environment shim routes these
 * paths to the selected environment, so the reader shows the documentation of
 * the binary it talks to.
 */

export type DocsPageRef = { slug: string; title: string; summary?: string };

export type DocsGroup = {
  id: string;
  title: string;
  summary: string;
  pages: DocsPageRef[];
};

export type DocsContents = { version: string; groups: DocsGroup[] };

export type DocsHeading = { level: number; text: string; anchor: string };

export type DocsPage = {
  version: string;
  slug: string;
  title: string;
  source_title?: string;
  lang?: string;
  summary: string;
  group: { id: string; title: string };
  anchor: string;
  markdown: string;
  headings: DocsHeading[];
  prev: DocsPageRef | null;
  next: DocsPageRef | null;
  url: string;
};

export type DocsFragment = { text: string; hit?: boolean };

export type DocsHit = {
  slug: string;
  title: string;
  group: string;
  anchor?: string;
  heading?: string;
  /** Empty for a section whose text is all in its subsections; older servers sent null. */
  snippet: DocsFragment[] | null;
};

export type DocsResult<T> =
  | { ok: true; data: T }
  | { ok: false; status: number; message: string };

async function getJSON<T>(
  path: string,
  signal: AbortSignal | undefined,
  validate: (value: unknown) => value is T,
): Promise<DocsResult<T>> {
  const init: RequestInit = { headers: { Accept: "application/json" } };
  if (signal) {
    init.signal = signal;
  }
  let res: Response;
  try {
    // The documentation is the local binary's: the page reads it from the
    // server it was loaded from, never through a remote, a node or a relay
    // (issue #401).
    res = await localFetch(path, init);
  } catch (e) {
    if ((e as { name?: string })?.name === "AbortError") {
      throw e;
    }
    return { ok: false, status: 0, message: String(e) };
  }
  if (!res.ok) {
    let message = `${res.status}`;
    try {
      const body = (await res.json()) as { error?: { message?: string } };
      message = body.error?.message || message;
    } catch (e) {
      if ((e as { name?: string })?.name === "AbortError") {
        throw e;
      }
      /* not JSON */
    }
    if (signal?.aborted) {
      throw new DOMException("The request was aborted", "AbortError");
    }
    return { ok: false, status: res.status, message };
  }
  try {
    const data: unknown = await res.json();
    if (!validate(data)) {
      return { ok: false, status: res.status, message: "unreadable response" };
    }
    return { ok: true, data };
  } catch (e) {
    if ((e as { name?: string })?.name === "AbortError") {
      throw e;
    }
    return { ok: false, status: res.status, message: String(e) };
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isPageRef(value: unknown): value is DocsPageRef {
  return (
    isRecord(value) &&
    typeof value.slug === "string" &&
    typeof value.title === "string" &&
    (value.summary === undefined || typeof value.summary === "string")
  );
}

function isDocsContents(value: unknown): value is DocsContents {
  return (
    isRecord(value) &&
    typeof value.version === "string" &&
    Array.isArray(value.groups) &&
    value.groups.every(
      (group) =>
        isRecord(group) &&
        typeof group.id === "string" &&
        typeof group.title === "string" &&
        typeof group.summary === "string" &&
        Array.isArray(group.pages) &&
        group.pages.every(isPageRef),
    )
  );
}

function isDocsPage(value: unknown): value is DocsPage {
  return (
    isRecord(value) &&
    typeof value.version === "string" &&
    typeof value.slug === "string" &&
    typeof value.title === "string" &&
    (value.source_title === undefined ||
      typeof value.source_title === "string") &&
    (value.lang === undefined || typeof value.lang === "string") &&
    typeof value.summary === "string" &&
    isRecord(value.group) &&
    typeof value.group.id === "string" &&
    typeof value.group.title === "string" &&
    typeof value.anchor === "string" &&
    typeof value.markdown === "string" &&
    Array.isArray(value.headings) &&
    value.headings.every(
      (heading) =>
        isRecord(heading) &&
        typeof heading.level === "number" &&
        typeof heading.text === "string" &&
        typeof heading.anchor === "string",
    ) &&
    (value.prev === null || isPageRef(value.prev)) &&
    (value.next === null || isPageRef(value.next)) &&
    typeof value.url === "string"
  );
}

function isDocsSearchResponse(value: unknown): value is { hits: DocsHit[] } {
  return (
    isRecord(value) &&
    Array.isArray(value.hits) &&
    value.hits.every(
      (hit) =>
        isRecord(hit) &&
        typeof hit.slug === "string" &&
        typeof hit.title === "string" &&
        typeof hit.group === "string" &&
        (hit.anchor === undefined || typeof hit.anchor === "string") &&
        (hit.heading === undefined || typeof hit.heading === "string") &&
        (hit.snippet === null ||
          (Array.isArray(hit.snippet) &&
            hit.snippet.every(
              (fragment) =>
                isRecord(fragment) &&
                typeof fragment.text === "string" &&
                (fragment.hit === undefined ||
                  typeof fragment.hit === "boolean"),
            ))),
    )
  );
}

export function fetchDocsContents(lang: string, signal?: AbortSignal) {
  return getJSON<DocsContents>(
    `/foxxycode/docs?lang=${encodeURIComponent(lang)}`,
    signal,
    isDocsContents,
  );
}

export function fetchDocsPage(ref: string, lang: string, signal?: AbortSignal) {
  return getJSON<DocsPage>(
    `/foxxycode/docs/page?ref=${encodeURIComponent(ref)}&lang=${encodeURIComponent(lang)}`,
    signal,
    isDocsPage,
  );
}

export async function searchDocs(
  q: string,
  lang: string,
  signal?: AbortSignal,
  limit = 20,
): Promise<DocsResult<DocsHit[]>> {
  const res = await getJSON<{ hits: DocsHit[] }>(
    `/foxxycode/docs/search?q=${encodeURIComponent(q)}&limit=${limit}&lang=${encodeURIComponent(lang)}`,
    signal,
    isDocsSearchResponse,
  );
  return res.ok ? { ok: true, data: res.data.hits || [] } : res;
}
