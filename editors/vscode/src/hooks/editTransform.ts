export type HookToolInput = Record<string, unknown>;

function requiredString(args: HookToolInput, key: string, tool: string): string {
  const value = args[key];
  if (typeof value !== "string") throw new Error(`${tool}: ${key} is required`);
  return value;
}

export function applyHookEdit(tool: string, args: HookToolInput, current: string): string {
  switch (tool) {
    case "write":
      return requiredString(args, "content", tool);
    case "edit":
      return edit(current, args);
    case "apply_patch": {
      const patch = typeof args.patch === "string" && args.patch.trim()
        ? args.patch
        : requiredString(args, "diff", tool);
      if (!patch.trim()) throw new Error("apply_patch: patch is required");
      return isV4A(patch) ? applyV4A(current, patch) : applyUnified(current, patch);
    }
    default:
      throw new Error(`not a content edit: ${tool}`);
  }
}

function edit(current: string, args: HookToolInput): string {
  let old = requiredString(args, "oldString", "edit");
  if ("replaceAll" in args && typeof args.replaceAll !== "boolean") {
    throw new Error("edit: replaceAll must be a boolean");
  }
  let replacement = requiredString(args, "newString", "edit");
  if (old) {
    const ending = detectLineEnding(current);
    old = convertToLineEnding(old, ending);
    replacement = convertToLineEnding(replacement, ending);
  }
  if (old && old === replacement) throw new Error("edit: oldString and newString must differ");
  if (!old) return replacement;
  const first = current.indexOf(old);
  if (first < 0) throw new Error("edit: oldString not found in file");
  if (args.replaceAll === true) return current.split(old).join(replacement);
  return current.slice(0, first) + replacement + current.slice(first + old.length);
}

type Hunk = { oldStart: number; oldCount: number; newCount: number };

function applyUnified(original: string, diff: string): string {
  const lines = splitFileLines(normalizeEol(original));
  const diffLines = normalizeEol(diff).split("\n");
  const result: string[] = [];
  let sourceIndex = 0;
  let sawHunk = false;
  let i = 0;
  while (i < diffLines.length) {
    const line = diffLines[i];
    if (!line.startsWith("@@")) {
      if ((!sawHunk && isUnifiedMetadata(line)) || line === "") {
        i++;
        continue;
      }
      throw new Error(`patch line ${quote(line)} outside a hunk`);
    }
    const hunk = parseHunk(line);
    const hunkStart = hunk.oldCount === 0 ? hunk.oldStart : Math.max(0, hunk.oldStart - 1);
    if (hunkStart < sourceIndex) throw new Error("patch hunk overlaps a previous hunk");
    if (hunkStart > lines.length) throw new Error("patch hunk starts out of range");
    result.push(...lines.slice(sourceIndex, hunkStart));
    sourceIndex = hunkStart;
    sawHunk = true;
    i++;
    let oldSeen = 0;
    let newSeen = 0;
    while (i < diffLines.length && !diffLines[i].startsWith("@@")) {
      const hunkLine = diffLines[i];
      if (hunkLine.startsWith("\\") ||
        (hunkLine === "" && oldSeen === hunk.oldCount && newSeen === hunk.newCount)) {
        i++;
        continue;
      }
      const text = hunkLine === "" ? "" : hunkLine.slice(1);
      switch (hunkLine === "" ? " " : hunkLine[0]) {
        case " ":
          verifySource(lines, sourceIndex, text, "context");
          result.push(text);
          sourceIndex++;
          oldSeen++;
          newSeen++;
          break;
        case "-":
          verifySource(lines, sourceIndex, text, "delete");
          sourceIndex++;
          oldSeen++;
          break;
        case "+":
          result.push(text);
          newSeen++;
          break;
        default:
          throw new Error(`patch hunk line ${quote(hunkLine)} has no valid prefix`);
      }
      i++;
    }
    if (oldSeen !== hunk.oldCount || newSeen !== hunk.newCount) {
      throw new Error(`patch hunk count mismatch: expected -${hunk.oldCount}/+${hunk.newCount}, got -${oldSeen}/+${newSeen}`);
    }
  }
  if (!sawHunk) throw new Error("patch contains no hunks");
  result.push(...lines.slice(sourceIndex));
  return restoreLineEndings(result.join("\n"), original);
}

function isUnifiedMetadata(line: string): boolean {
  return line === "" || line.startsWith("diff ") || line.startsWith("index ") ||
    line.startsWith("--- ") || line.startsWith("+++ ");
}

function verifySource(lines: string[], index: number, expected: string, kind: string): void {
  if (index >= lines.length) throw new Error(`patch ${kind} mismatch: expected ${quote(expected)}, found end of file`);
  if (lines[index] !== expected) {
    throw new Error(`patch ${kind} mismatch at line ${index + 1}: expected ${quote(expected)}, found ${quote(lines[index])}`);
  }
}

function parseHunk(line: string): Hunk {
  const inner = line.slice(2);
  const end = inner.indexOf("@@");
  if (end < 0) throw new Error(`invalid hunk header ${quote(line)}`);
  const fields = inner.slice(0, end).trim().split(/\s+/);
  if (fields.length < 2) throw new Error(`invalid hunk header ${quote(line)}`);
  const old = parseRange(fields[0], "-");
  const next = parseRange(fields[1], "+");
  return { oldStart: old[0], oldCount: old[1], newCount: next[1] };
}

function parseRange(value: string, prefix: string): [number, number] {
  if (value.length < 2 || value[0] !== prefix) throw new Error(`invalid patch range ${quote(value)}`);
  const parts = value.slice(1).split(",", 2);
  const start = Number(parts[0]);
  const count = parts.length === 2 ? Number(parts[1]) : 1;
  if (!Number.isInteger(start) || !Number.isInteger(count) || start < 0 || count < 0) {
    throw new Error(`invalid patch range ${quote(value)}`);
  }
  return [start, count];
}

type Chunk = {
  context: string;
  oldLines: string[];
  newLines: string[];
  eof: boolean;
};

function isV4A(diff: string): boolean {
  if (diff.includes("*** Begin Patch")) return true;
  return diff.split("\n").some((line) => {
    const trimmed = line.trim();
    if (!trimmed.startsWith("@@")) return false;
    const inner = trimmed.slice(2).trim().replace(/@@$/, "").trim();
    if (!inner) return true;
    if (inner.startsWith("-")) {
      const start = inner.split(" ")[0].slice(1).split(",")[0];
      if (/^\d+$/.test(start)) return false;
    }
    return true;
  });
}

function applyV4A(original: string, diff: string): string {
  const chunks = parseV4A(normalizeEol(diff));
  if (chunks.length === 0) throw new Error("patch contains no change hunks");
  const lines = splitFileLines(normalizeEol(original));
  const replacements: { start: number; oldLength: number; newLines: string[] }[] = [];
  let lineIndex = 0;
  for (const chunk of chunks) {
    if (chunk.context) {
      const found = seek(lines, [chunk.context], lineIndex, false);
      if (found === null) throw new Error(`patch context not found: ${quote(chunk.context)}`);
      lineIndex = found + 1;
    }
    if (chunk.oldLines.length === 0) {
      const insertAt = chunk.context
        ? lineIndex
        : lines.length > 0 && lines[lines.length - 1] === "" ? lines.length - 1 : lines.length;
      replacements.push({ start: insertAt, oldLength: 0, newLines: [...chunk.newLines] });
      continue;
    }
    let pattern = [...chunk.oldLines];
    let newLines = [...chunk.newLines];
    let found = seek(lines, pattern, lineIndex, chunk.eof);
    if (found === null && pattern[pattern.length - 1] === "") {
      pattern = pattern.slice(0, -1);
      if (newLines[newLines.length - 1] === "") newLines = newLines.slice(0, -1);
      found = seek(lines, pattern, lineIndex, chunk.eof);
    }
    if (found === null) throw new Error(`patch context not found in file:\n${chunk.oldLines.join("\n")}`);
    replacements.push({ start: found, oldLength: pattern.length, newLines });
    lineIndex = found + pattern.length;
  }
  const result = [...lines];
  for (const replacement of replacements.reverse()) {
    result.splice(replacement.start, replacement.oldLength, ...replacement.newLines);
  }
  return restoreLineEndings(result.join("\n"), original);
}

function parseV4A(diff: string): Chunk[] {
  const chunks: Chunk[] = [];
  let current: Chunk | null = null;
  const flush = (): void => {
    if (current && (current.oldLines.length > 0 || current.newLines.length > 0)) chunks.push(current);
    current = null;
  };
  for (const line of diff.split("\n")) {
    const trimmed = line.trim();
    if (trimmed === "*** Begin Patch") continue;
    if (trimmed === "*** End Patch") {
      flush();
      break;
    }
    if (trimmed.startsWith("*** Add File:") || trimmed.startsWith("*** Delete File:") ||
      trimmed.startsWith("*** Update File:") || trimmed.startsWith("*** Move to:") ||
      trimmed.startsWith("*** Environment ID:") || (!current && (trimmed.startsWith("--- ") || trimmed.startsWith("+++ ")))) continue;
    if (trimmed === "@@" || trimmed.startsWith("@@ ")) {
      flush();
      current = { context: trimmed === "@@" ? "" : trimmed.slice(2).trim(), oldLines: [], newLines: [], eof: false };
      continue;
    }
    if (trimmed === "*** End of File") {
      if (!current) throw new Error("patch: End of File without a preceding hunk");
      current.eof = true;
      continue;
    }
    if (!current) {
      if (line === "") continue;
      if (line[0] !== " " && line[0] !== "+" && line[0] !== "-") continue;
      current = { context: "", oldLines: [], newLines: [], eof: false };
    }
    if (line === "") {
      current.oldLines.push("");
      current.newLines.push("");
    } else if (line[0] === " ") {
      current.oldLines.push(line.slice(1));
      current.newLines.push(line.slice(1));
    } else if (line[0] === "+") {
      current.newLines.push(line.slice(1));
    } else if (line[0] === "-") {
      current.oldLines.push(line.slice(1));
    } else {
      throw new Error(`patch hunk line ${quote(line)} has no valid prefix`);
    }
  }
  flush();
  return chunks;
}

function seek(lines: string[], pattern: string[], start: number, eof: boolean): number | null {
  if (pattern.length === 0) return start;
  if (pattern.length > lines.length) return null;
  const searchStart = eof ? Math.max(0, lines.length - pattern.length) : start;
  const comparators = [
    (a: string, b: string) => a === b,
    (a: string, b: string) => a.replace(/[ \t]+$/, "") === b.replace(/[ \t]+$/, ""),
    (a: string, b: string) => a.trim() === b.trim(),
  ];
  for (const equal of comparators) {
    for (let i = searchStart; i <= lines.length - pattern.length; i++) {
      if (pattern.every((value, j) => equal(lines[i + j], value))) return i;
    }
  }
  return null;
}

function splitFileLines(text: string): string[] {
  const lines = text.split("\n");
  return lines.length > 0 && lines[lines.length - 1] === "" ? lines.slice(0, -1) : lines;
}

function detectLineEnding(text: string): string {
  for (let i = 0; i < text.length; i++) {
    if (text[i] === "\n") return "\n";
    if (text[i] === "\r") return text[i + 1] === "\n" ? "\r\n" : "\r";
  }
  return "\n";
}

function normalizeEol(text: string): string {
  return text.replace(/\r\n/g, "\n").replace(/\r/g, "\n");
}

function convertToLineEnding(text: string, ending: string): string {
  const normalized = normalizeEol(text);
  return ending === "\n" ? normalized : normalized.replace(/\n/g, ending);
}

function restoreLineEndings(text: string, source: string): string {
  let normalized = normalizeEol(text);
  if (source.endsWith("\n") || source.endsWith("\r")) {
    if (normalized) normalized += "\n";
  } else {
    normalized = normalized.replace(/\n$/, "");
  }
  return convertToLineEnding(normalized, detectLineEnding(source));
}

function quote(text: string): string {
  return `"${text.replace(/"/g, '\\"')}"`;
}
