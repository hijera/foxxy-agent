import { useEffect, useMemo, useRef, useState } from "react";
import type { CSSProperties } from "react";
import { useT } from "../i18n/I18nProvider";
import { Chevron } from "../components/Chevron";
import { copyText } from "../clipboard";
import { IconMore } from "../files/windowIcons";
import { SessionRowMenu } from "../sessions/SessionRowMenu";
import type { SessionRowMenuItem } from "../sessions/SessionRowMenu";
import { parseDiffPatch } from "../messages/parseDiff";
import type { ParsedDiffLine } from "../messages/parseDiff";
import { lineNumberDigits, toSplitRows, toUnifiedRows } from "./diffRows";
import type { SplitRow, UnifiedRow } from "./diffRows";
import type { DiffView } from "./diffViewPrefs";
import { languageForPath } from "./diffLanguage";
import { highlightLine } from "./highlightLine";
import type { HighlightSpan } from "./highlightLine";
import { baseName, dirName, statusKey } from "./sessionChangesText";
import type { ChangedFile } from "./types";

/** Token spans per line, keyed by the line itself: both row builders hand back
 *  the same objects the parser produced, so one lookup serves either view. */
type HighlightMap = Map<ParsedDiffLine, HighlightSpan[]>;

/** The digits every number cell of the file makes room for, as the style
 *  of its diff: the stylesheet sizes `.dv-num` from it. */
function gutterStyle(digits: number): CSSProperties {
  return { "--dv-num-digits": String(digits) } as CSSProperties;
}

/** A line number cell; blank on the side a line does not exist. */
function LineNo({ value }: { value: number | null }) {
  return <span className="dv-num">{value === null ? "" : String(value)}</span>;
}

/** The code of one line, coloured when the file has a known language. */
function CodeCell({
  line,
  highlight,
}: {
  line: ParsedDiffLine;
  highlight: HighlightMap;
}) {
  const spans = highlight.get(line);
  if (!spans) {
    return <span className="dv-code">{line.content}</span>;
  }
  return (
    <span className="dv-code">
      {spans.map((span, i) => (
        <span key={i} className={span.className || undefined}>
          {span.text}
        </span>
      ))}
    </span>
  );
}

function UnifiedBody({
  rows,
  highlight,
  digits,
}: {
  rows: UnifiedRow[];
  highlight: HighlightMap;
  digits: number;
}) {
  return (
    <div className="dv-diff dv-diff--unified" style={gutterStyle(digits)}>
      {rows.map((row, i) =>
        row.kind === "gap" ? (
          <div key={`gap-${i}`} className="dv-gap" aria-hidden="true" />
        ) : (
          <div key={i} className={"dv-line dv-line--" + row.line.kind}>
            <LineNo value={row.line.oldNo} />
            <LineNo value={row.line.newNo} />
            <CodeCell line={row.line} highlight={highlight} />
          </div>
        ),
      )}
    </div>
  );
}

/** One half of a split row. A missing line is a filler cell, not a blank line:
 *  it keeps the two columns aligned without pretending the file has content. */
function SplitSide({
  line,
  side,
  highlight,
}: {
  line: ParsedDiffLine | null;
  side: "old" | "new";
  highlight: HighlightMap;
}) {
  if (line === null) {
    return <span className="dv-side dv-side--empty" aria-hidden="true" />;
  }
  const changed = side === "old" ? line.kind === "del" : line.kind === "add";
  return (
    <span className={"dv-side dv-side--" + (changed ? line.kind : "ctx")}>
      <LineNo value={side === "old" ? line.oldNo : line.newNo} />
      <CodeCell line={line} highlight={highlight} />
    </span>
  );
}

function SplitBody({
  rows,
  highlight,
  digits,
}: {
  rows: SplitRow[];
  highlight: HighlightMap;
  digits: number;
}) {
  return (
    <div className="dv-diff dv-diff--split" style={gutterStyle(digits)}>
      {rows.map((row, i) =>
        row.kind === "gap" ? (
          <div key={`gap-${i}`} className="dv-gap" aria-hidden="true" />
        ) : (
          <div key={i} className="dv-split-row">
            <SplitSide line={row.left} side="old" highlight={highlight} />
            <SplitSide line={row.right} side="new" highlight={highlight} />
          </div>
        ),
      )}
    </div>
  );
}

function ReviewCheck() {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="m4 12 5 5L20 6" />
    </svg>
  );
}

/**
 * One file of the edits window: a header that names it and states its line
 * counts, over its diff.
 *
 * The header keeps the file actions next to the name and line counts.
 */
export function DiffFileSection(props: {
  file: ChangedFile;
  /** Empty until the patch lands; binary files never get one. */
  patch: string;
  loading: boolean;
  error: string;
  collapsed: boolean;
  view: DiffView;
  onToggle: () => void;
  /** Registers the section element so the toolbar can scroll to it. */
  registerRef: (path: string, el: HTMLDivElement | null) => void;
  /** Puts this file back at HEAD, after asking. */
  onDiscard?: (() => void) | undefined;
  discardBusy?: boolean;
  accepted?: boolean;
  onAccept?: (() => void) | undefined;
  onOpenNative?: (() => void) | undefined;
}) {
  const { t } = useT();
  const [copied, setCopied] = useState(false);
  const [menuAnchor, setMenuAnchor] = useState<DOMRect | null>(null);
  const moreRef = useRef<HTMLButtonElement>(null);
  const file = props.file;
  const dir = dirName(file.path);
  const rejectTitle = t(
    file.status === "added"
      ? "changes.review.rejectAddedTitle"
      : "changes.discardFileTitle",
    {
      name: file.path,
    },
  );

  // Parsing and colouring depend on the patch, not on how it is drawn, so
  // flipping between unified and split does not re-highlight the file.
  const parsed = useMemo(() => {
    if (!props.patch) {
      return null;
    }
    const hunks = parseDiffPatch(props.patch, file.path).hunks;
    const language = languageForPath(file.path);
    const highlight: HighlightMap = new Map();
    if (language) {
      for (const hunk of hunks) {
        for (const line of hunk.lines) {
          const spans = highlightLine(line.content, language);
          if (spans) {
            highlight.set(line, spans);
          }
        }
      }
    }
    return { hunks, highlight, digits: lineNumberDigits(hunks) };
  }, [props.patch, file.path]);

  const rows = useMemo(() => {
    if (!parsed) {
      return null;
    }
    return props.view === "split"
      ? { split: toSplitRows(parsed.hunks) }
      : { unified: toUnifiedRows(parsed.hunks) };
  }, [parsed, props.view]);

  useEffect(() => {
    if (!copied) return;
    const timeout = window.setTimeout(() => setCopied(false), 1200);
    return () => window.clearTimeout(timeout);
  }, [copied]);

  const closeMenu = () => {
    setMenuAnchor(null);
    moreRef.current?.focus({ preventScroll: true });
  };
  const menuLabel = t("changes.viewer.fileActions", { name: file.path });
  const menuItems: SessionRowMenuItem[] = [
    {
      key: "copy",
      label: t("changes.viewer.copyPath"),
      testId: `dv-copy-${file.path}`,
      onPick: () => void copyText(file.path).then(setCopied),
    },
  ];
  if (props.onOpenNative) {
    menuItems.push({
      key: "open-in-ide",
      label: t("changes.viewer.openInIde"),
      testId: `dv-menu-open-in-ide-${file.path}`,
      onPick: props.onOpenNative,
    });
  }

  return (
    <div
      className={"dv-file dv-file--" + file.status}
      data-testid={`dv-file-${file.path}`}
      ref={(el) => props.registerRef(file.path, el)}
    >
      <div className="dv-file-head">
        <button
          type="button"
          className="dv-file-title"
          aria-expanded={!props.collapsed}
          data-testid={`dv-file-toggle-${file.path}`}
          onClick={props.onToggle}
          title={`${file.path} (${t(statusKey(file.status))})`}
        >
          <Chevron open={!props.collapsed} />
          <span className="dv-file-path">
            {dir ? <span className="dv-file-dir">{dir + "/"}</span> : null}
            <span className="dv-file-name">{baseName(file.path)}</span>
          </span>
        </button>

        <span className="dv-file-actions">
          <button
            ref={moreRef}
            type="button"
            className="dv-icon-btn"
            title={copied ? t("changes.viewer.copied") : menuLabel}
            aria-label={menuLabel}
            aria-haspopup="menu"
            aria-expanded={menuAnchor !== null}
            data-testid={`dv-more-${file.path}`}
            onClick={(event) => {
              const anchor = event.currentTarget.getBoundingClientRect();
              setMenuAnchor((current) => (current ? null : anchor));
            }}
          >
            {copied ? <ReviewCheck /> : <IconMore />}
          </button>
          {props.accepted ? (
            <span
              className="dv-review-state"
              title={t("changes.review.accepted")}
            >
              <ReviewCheck />
              <span className="dv-review-label">
                {t("changes.review.accepted")}
              </span>
            </span>
          ) : props.onAccept ? (
            <button
              type="button"
              className="dv-review-btn"
              aria-label={t("changes.review.accept")}
              title={t("changes.review.acceptTitle")}
              onClick={props.onAccept}
              disabled={props.discardBusy}
            >
              <ReviewCheck />
              <span className="dv-review-label">
                {t("changes.review.accept")}
              </span>
            </button>
          ) : null}
          {props.onDiscard ? (
            <button
              type="button"
              className="dv-review-btn dv-review-btn--reject"
              title={rejectTitle}
              aria-label={rejectTitle}
              disabled={props.discardBusy === true}
              data-testid={`dv-discard-${file.path}`}
              onClick={props.onDiscard}
            >
              <svg
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                strokeWidth="2"
                strokeLinecap="round"
                strokeLinejoin="round"
                aria-hidden="true"
              >
                <path d="M9 14 4 9l5-5M4 9h10.5a5.5 5.5 0 0 1 0 11H11" />
              </svg>
              <span className="dv-review-label">
                {t("changes.review.reject")}
              </span>
            </button>
          ) : null}
        </span>

        {/* Git's counts close the row, at its right end. */}
        {file.binary ? (
          <span className="dv-file-stat dv-file-stat--binary">
            {t("changes.binary")}
          </span>
        ) : (
          <span className="dv-file-stat">
            <span className="changes-add">{"+" + file.additions}</span>
            <span className="changes-del">{"−" + file.deletions}</span>
          </span>
        )}
      </div>

      <SessionRowMenu
        open={menuAnchor !== null}
        anchor={menuAnchor}
        items={menuItems}
        ariaLabel={menuLabel}
        onClose={closeMenu}
        className="dv-file-menu"
        focusFirst
      />

      {props.collapsed ? null : (
        <div className="dv-file-body">
          {file.binary ? (
            <div className="dv-note">{t("changes.binaryBody")}</div>
          ) : props.error ? (
            <div className="dv-note dv-note--error">{props.error}</div>
          ) : rows && parsed ? (
            <>
              {rows.unified ? (
                <UnifiedBody
                  rows={rows.unified}
                  highlight={parsed.highlight}
                  digits={parsed.digits}
                />
              ) : null}
              {rows.split ? (
                <SplitBody
                  rows={rows.split}
                  highlight={parsed.highlight}
                  digits={parsed.digits}
                />
              ) : null}
              {file.truncated ? (
                <div className="dv-note">{t("changes.truncated")}</div>
              ) : null}
            </>
          ) : props.loading ? (
            <div className="dv-note">{t("changes.viewer.loadingFile")}</div>
          ) : null}
        </div>
      )}
    </div>
  );
}
