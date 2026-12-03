/**
 * Path-bearing transfers used by VS Code. Explorer sends all selected paths
 * in CodeFiles; the internal URI list can carry more than the standard list.
 */
export const VS_CODE_FILES = "codefiles";
export const VS_CODE_URI_LIST = "application/vnd.code.uri-list";

/** Converts a **`file://`** / **`vscode-file://`** URI to a filesystem path, or null. */
function uriToPath(raw: string): string | null {
  const s = raw.trim();
  if (s === "" || s.startsWith("#")) {
    return null;
  }
  const m = /^(?:vscode-file|file):\/\/[^/?#]*(\/[^?#]*)/i.exec(s);
  if (!m) {
    return null;
  }
  let path: string;
  try {
    path = decodeURIComponent(m[1]!);
  } catch {
    path = m[1]!;
  }
  // Windows drive URIs decode to "/C:/x" — drop the leading slash.
  if (/^\/[a-zA-Z]:\//.test(path)) {
    path = path.slice(1);
  }
  return path;
}

/** True for absolute POSIX (**`/x`**) or Windows (**`C:\x`** / **`C:/x`**) paths. */
function looksAbsolute(s: string): boolean {
  return s.startsWith("/") || /^[a-zA-Z]:[\\/]/.test(s);
}

/** Decodes a VS Code transfer that carries a JSON array of strings. */
function stringList(raw: string | null | undefined): string[] {
  if (!raw) {
    return [];
  }
  try {
    const parsed = JSON.parse(raw);
    if (!Array.isArray(parsed)) {
      return [];
    }
    return parsed.filter((x): x is string => typeof x === "string");
  } catch {
    // Not the payload we expected; the other sources still apply.
    return [];
  }
}

function uriListPaths(raw: string | null | undefined): string[] {
  return (raw || "")
    .split(/\r?\n/)
    .map(uriToPath)
    .filter((path): path is string => path !== null);
}

/**
 * Prefers complete VS Code transfers. Standard file URIs and ResourceURLs
 * cover older builds; plain text is a fallback for a recognized file drop.
 */
export function parseDroppedPaths(input: {
  codeFiles?: string | null;
  codeUriList?: string | null;
  uriList?: string | null;
  resourceUrls?: string | null;
  plain?: string | null;
}): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  const push = (p: string) => {
    const t = p.trim();
    if (t !== "" && !seen.has(t)) {
      seen.add(t);
      out.push(t);
    }
  };

  for (const path of stringList(input.codeFiles)) {
    if (looksAbsolute(path.trim())) {
      push(path);
    }
  }
  if (out.length > 0) {
    return out;
  }

  for (const path of uriListPaths(input.codeUriList)) {
    push(path);
  }
  if (out.length > 0) {
    return out;
  }

  for (const path of uriListPaths(input.uriList)) {
    push(path);
  }

  if (input.resourceUrls) {
    for (const uri of stringList(input.resourceUrls)) {
      const p = uriToPath(uri);
      if (p) {
        push(p);
      }
    }
  }

  if (out.length === 0 && input.plain) {
    for (const line of input.plain.split(/\r?\n/)) {
      const s = line.trim();
      if (s === "" || s.startsWith("#")) {
        continue;
      }
      const asUri = uriToPath(s);
      if (asUri) {
        push(asUri);
      } else if (looksAbsolute(s)) {
        push(s);
      }
    }
  }

  return out;
}
