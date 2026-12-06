/**
 * `/docs [page or words]` typed in the composer, the console's help command:
 * in the web UI it opens the documentation reader rather than going to the
 * agent. Returns what follows the command, "" for the command alone, or null
 * when the draft is not that command.
 */
export function parseDocsCommand(text: string): string | null {
  const m = /^\/docs(?:\s+([\s\S]*))?$/.exec(text.trim());
  return m ? (m[1] ?? "").trim() : null;
}

/**
 * Whether `/docs <arg>` opens the page the server resolved it to, or searches:
 * the console's rule (external/cli/docs_modal.go). A reference (it has a `/`,
 * a `#` or a `:`) opens the page. Otherwise the argument opens the page when
 * it equals the title of the page it was resolved to, in the language the page
 * is served in or in its English source title; anything else is a search.
 */
export function docsCommandOpensPage(
  arg: string,
  resolvedTitle: string,
  sourceTitle?: string,
): boolean {
  if (/[/#:]/.test(arg)) {
    return true;
  }
  const title = arg.trim().toLowerCase();
  return (
    title === resolvedTitle.trim().toLowerCase() ||
    title === sourceTitle?.trim().toLowerCase()
  );
}
