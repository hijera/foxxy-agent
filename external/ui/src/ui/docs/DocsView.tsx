import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from "react";
import { Chevron } from "../components/Chevron";
import { useT } from "../i18n/I18nProvider";
import { Markdown } from "../markdown/Markdown";
import { appNavHrefDocs } from "../scheduler/hashRoute";
import { sameTabInAppNavClick } from "../nav/sameTabInAppNav";
import {
  fetchDocsContents,
  fetchDocsPage,
  searchDocs,
  type DocsContents,
  type DocsHit,
  type DocsPage,
} from "./api";
import { ImageLightbox } from "../components/ImageLightbox";
import {
  addHeadingLinks,
  askDraftFor,
  assignHeadingIds,
  outlineHeadings,
  sectionAnchorAt,
  snippetText,
} from "./docsReader";

const SEARCH_DEBOUNCE_MS = 120;

/**
 * The documentation reader: FoxxyCode's own documentation as the binary carries
 * it, read like a book. The contents on the left (a search box over them),
 * the page in the middle with the page before and after it at the foot, the
 * sections of the page on the right. "Ask the agent" opens a chat with the
 * page, or the section the selection sits in, mentioned as `@foxxycode:` and the
 * selection quoted.
 */
export function DocsView(props: {
  /** The page to show; null shows the first page of the contents. */
  slug: string | null;
  anchor: string | null;
  /** Moves the reader, as following a link does. */
  onOpen: (
    slug: string,
    anchor?: string | null,
    opts?: { replace?: boolean },
  ) => void;
  /** Starts a chat with a draft; absent where there is no chat to start. */
  onAsk?: (draft: string) => void;
  onClose?: () => void;
  headerSlot?: ReactNode;
  /** A search to show, from `/docs <words>` in the composer; a new nonce shows it again. */
  searchSeed?: { query: string; nonce: number };
}) {
  const { t, locale } = useT();
  const { slug, anchor, onOpen } = props;
  const [contents, setContents] = useState<DocsContents | null>(null);
  const [page, setPage] = useState<DocsPage | null>(null);
  const [contentsError, setContentsError] = useState("");
  const [pageError, setPageError] = useState("");
  const [pageReloadKey, setPageReloadKey] = useState(0);
  const [contentsReloadKey, setContentsReloadKey] = useState(0);
  const [pagePending, setPagePending] = useState(false);
  const [contentsPending, setContentsPending] = useState(false);
  const [query, setQuery] = useState("");
  const [hitsState, setHitsState] = useState<{
    query: string;
    locale: string;
    hits: DocsHit[];
  } | null>(null);
  const [hitIndex, setHitIndex] = useState(0);
  // The results hang under the search box while it is in use.
  const [resultsOpen, setResultsOpen] = useState(false);
  const [tocOpen, setTocOpen] = useState(false);
  // On a narrow stacked shell On this page is a fold above the page too.
  const [outlineOpen, setOutlineOpen] = useState(false);
  const [selection, setSelection] = useState("");
  // The image opened over the page, if any.
  const [lightbox, setLightbox] = useState<{ src: string; alt: string } | null>(
    null,
  );
  // The section being read, followed as the page scrolls ("On this page").
  const [reading, setReading] = useState<string | null>(null);
  const articleRef = useRef<HTMLElement | null>(null);
  const viewRef = useRef<HTMLElement | null>(null);
  const bodyRef = useRef<HTMLDivElement | null>(null);
  const searchRef = useRef<HTMLInputElement | null>(null);
  const searchBoxRef = useRef<HTMLDivElement | null>(null);
  const contentsFetchedFor = useRef<string | null>(null);
  const pageFetchedFor = useRef<{
    slug: string;
    locale: string;
    anchor: string | null;
  } | null>(null);

  // /docs <words> arrives as a search already typed, its results open under it.
  const seedQuery = props.searchSeed?.query;
  const seedNonce = props.searchSeed?.nonce;
  useEffect(() => {
    if (seedNonce === undefined || !seedQuery) {
      return;
    }
    setQuery(seedQuery);
    setHitIndex(0);
    setResultsOpen(true);
    searchRef.current?.focus();
  }, [seedQuery, seedNonce]);

  useEffect(() => {
    const ac = new AbortController();
    let active = true;
    setContentsPending(true);
    void fetchDocsContents(locale, ac.signal)
      .then((res) => {
        if (!active) return;
        if (res.ok) {
          contentsFetchedFor.current = locale;
          setContents(res.data);
          setContentsError("");
        } else {
          setContentsError(res.message);
        }
      })
      .catch(() => {})
      .finally(() => {
        if (active) setContentsPending(false);
      });
    return () => {
      active = false;
      setContentsPending(false);
      ac.abort();
    };
  }, [locale, contentsReloadKey]);

  // No page named: the reader opens on the first page of the contents.
  useEffect(() => {
    if (!slug && contents) {
      const first = contents.groups[0]?.pages[0];
      if (first) {
        onOpen(first.slug, null, { replace: true });
      }
    }
  }, [slug, contents, onOpen]);

  const scrolledRef = useRef<{
    slug: string | null;
    anchor: string | null;
  } | null>(null);
  // What the page on screen was read as. A failed read may not leave a page
  // from another slug or another language standing beside its error as if it
  // were the answer.
  useEffect(() => {
    if (!slug) {
      return undefined;
    }
    const held = pageFetchedFor.current;
    const routeSatisfied =
      held &&
      held.slug === slug &&
      held.locale === locale &&
      page?.slug === slug &&
      ((anchor && page.headings.some((h) => h.anchor === anchor)) ||
        (!anchor && held.anchor === null));
    if (routeSatisfied) {
      setPagePending(false);
      setPageError("");
      return undefined;
    }
    const ac = new AbortController();
    const requestHash = window.location.hash;
    let active = true;
    setPagePending(true);
    void (async () => {
      let res = await fetchDocsPage(
        anchor ? `${slug}#${anchor}` : slug,
        locale,
        ac.signal,
      );
      if (
        !active ||
        ac.signal.aborted ||
        window.location.hash !== requestHash
      ) {
        return;
      }
      let fallback = false;
      if (!res.ok && anchor && res.status === 404) {
        res = await fetchDocsPage(slug, locale, ac.signal);
        if (
          !active ||
          ac.signal.aborted ||
          window.location.hash !== requestHash
        ) {
          return;
        }
        fallback = res.ok;
      }
      if (res.ok) {
        pageFetchedFor.current = {
          slug,
          locale,
          anchor: fallback ? null : anchor,
        };
        setPage(res.data);
        setPageError("");
        if (fallback) {
          onOpen(slug, null, { replace: true });
        }
      } else {
        setPageError(res.message);
        const held = pageFetchedFor.current;
        if (!held || held.slug !== slug || held.locale !== locale) {
          pageFetchedFor.current = null;
          scrolledRef.current = null;
          setPage(null);
        }
      }
    })()
      .catch(() => {})
      .finally(() => {
        if (active) {
          setPagePending(false);
        }
      });
    return () => {
      active = false;
      ac.abort();
    };
  }, [slug, anchor, locale, pageReloadKey]);

  // Opening another page folds the contents and "On this page" shut; a
  // re-read of the same page in another language leaves the reader's folds
  // as they are.
  useEffect(() => {
    setTocOpen(false);
    setOutlineOpen(false);
  }, [slug]);

  // Headings get the anchors the server computed, then the reader scrolls to
  // the section the address names, or to the top of a page just opened. A
  // re-read of the same page in another language keeps the place the reader
  // is at: only a new page or a new anchor scrolls.
  useLayoutEffect(() => {
    const root = articleRef.current;
    if (!root || !page || page.slug !== slug) {
      return;
    }
    assignHeadingIds(root, page.headings);
    addHeadingLinks(root, page.slug, (heading) =>
      t("docs.anchor.label", { heading }),
    );
    const canonicalAnchor =
      anchor && page.headings.some((h) => h.anchor === anchor)
        ? anchor
        : page.anchor || anchor;
    const fetched = pageFetchedFor.current;
    if (
      anchor &&
      page.anchor &&
      page.anchor !== anchor &&
      fetched &&
      fetched.slug === slug &&
      fetched.anchor === anchor
    ) {
      onOpen(slug, page.anchor, { replace: true });
      return;
    }
    const last = scrolledRef.current;
    if (last && last.slug === slug && last.anchor === canonicalAnchor) {
      return;
    }
    scrolledRef.current = { slug, anchor: canonicalAnchor };
    const target = canonicalAnchor
      ? root.querySelector(`[id="${CSS.escape(canonicalAnchor)}"]`)
      : null;
    if (target instanceof HTMLElement) {
      target.scrollIntoView?.({ block: "start" });
    } else {
      root.closest(".docs-body")?.scrollTo?.({ top: 0 });
    }
  }, [page, slug, anchor, onOpen, t]);

  // The header is laid on the columns of the page, but only the body scrolls:
  // a classic scrollbar takes its width out of the body alone. The body gives
  // that width out of its right padding (--docs-scrollbar in styles.css), so
  // the text ends where the search does and the header keeps the same inset
  // on both sides. The scrollbar's room is reserved from the first frame
  // (scrollbar-gutter: stable), so the width here is that reserved gutter,
  // not a bar that comes and goes with the page's height.
  useLayoutEffect(() => {
    const view = viewRef.current;
    const body = bodyRef.current;
    if (!view || !body) return undefined;
    const apply = () => {
      const style = getComputedStyle(body);
      const borders =
        (parseFloat(style.borderLeftWidth) || 0) +
        (parseFloat(style.borderRightWidth) || 0);
      const gutter = Math.max(0, body.offsetWidth - body.clientWidth - borders);
      view.style.setProperty("--docs-scrollbar", `${gutter}px`);
    };
    apply();
    if (typeof ResizeObserver === "undefined") return undefined;
    const ro = new ResizeObserver(apply);
    ro.observe(body);
    const layout = body.querySelector(".docs-layout");
    if (layout) ro.observe(layout);
    return () => ro.disconnect();
  }, []);

  const hits =
    hitsState?.query === query.trim() && hitsState.locale === locale
      ? hitsState.hits
      : null;

  // The selected hit stays in view as Up and Down move it.
  useEffect(() => {
    document
      .getElementById(`docs-hit-${hitIndex}`)
      ?.scrollIntoView?.({ block: "nearest" });
  }, [hitIndex, hits]);

  // "On this page" follows the reader: the section whose heading last went
  // past the top of the body under the header is the one being read.
  useEffect(() => {
    const root = articleRef.current;
    const scroller = root?.closest(".docs-body");
    setReading(null);
    if (!root || !scroller || !page) {
      return undefined;
    }
    let frame = 0;
    const update = () => {
      frame = 0;
      const top = scroller.getBoundingClientRect().top + 44;
      let current: string | null = null;
      root.querySelectorAll("h2[id], h3[id]").forEach((el) => {
        if (el.getBoundingClientRect().top <= top) {
          current = el.id;
        }
      });
      setReading(current);
    };
    const onScroll = () => {
      if (!frame) {
        frame = window.requestAnimationFrame(update);
      }
    };
    scroller.addEventListener("scroll", onScroll, { passive: true });
    update();
    return () => {
      scroller.removeEventListener("scroll", onScroll);
      if (frame) {
        window.cancelAnimationFrame(frame);
      }
    };
  }, [page]);

  // "/" jumps to the search box, as it does on documentation sites.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey) {
        return;
      }
      const el = document.activeElement;
      if (
        document.querySelector(".docs-lightbox") ||
        el instanceof HTMLInputElement ||
        el instanceof HTMLTextAreaElement ||
        (el instanceof HTMLElement && el.isContentEditable)
      ) {
        return;
      }
      e.preventDefault();
      searchRef.current?.focus();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  // The search runs as the query is typed, the last answer winning.
  useEffect(() => {
    const q = query.trim();
    if (!q) {
      setHitsState(null);
      return undefined;
    }
    const ac = new AbortController();
    const timer = window.setTimeout(() => {
      void searchDocs(q, locale, ac.signal)
        .then((res) => {
          setHitsState({ query: q, locale, hits: res.ok ? res.data : [] });
          setHitIndex(0);
        })
        .catch(() => {});
    }, SEARCH_DEBOUNCE_MS);
    return () => {
      window.clearTimeout(timer);
      ac.abort();
    };
  }, [query, locale]);

  // What the reader selected on the page: "Ask the agent" quotes it.
  useEffect(() => {
    const onChange = () => {
      const sel = document.getSelection();
      const root = articleRef.current;
      if (
        !sel ||
        sel.isCollapsed ||
        !root ||
        !sel.anchorNode ||
        !root.contains(sel.anchorNode)
      ) {
        setSelection("");
        return;
      }
      setSelection(sel.toString());
    };
    document.addEventListener("selectionchange", onChange);
    return () => document.removeEventListener("selectionchange", onChange);
  }, []);

  const ask = useCallback(() => {
    if (!page || !props.onAsk) {
      return;
    }
    const sel = document.getSelection();
    const root = articleRef.current;
    let section = anchor;
    if (selection && sel && sel.anchorNode && root) {
      section = sectionAnchorAt(root, sel.anchorNode);
    }
    props.onAsk(askDraftFor(page.slug, section, selection));
  }, [page, props, anchor, selection]);

  const openHit = useCallback(
    (hit: DocsHit | undefined) => {
      if (hit) {
        setResultsOpen(false);
        searchRef.current?.blur();
        onOpen(hit.slug, hit.anchor || null);
      }
    },
    [onOpen],
  );

  const onSearchKey = (e: KeyboardEvent<HTMLInputElement>) => {
    // Escape clears a search; in an empty box it is left to the rail, which
    // closes the reader (nav/railEscape.ts).
    if (e.key === "Escape") {
      if (query) {
        e.preventDefault();
        setQuery("");
        setResultsOpen(false);
      }
      return;
    }
    if (!hits || hits.length === 0) {
      return;
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setHitIndex((i) => Math.min(hits.length - 1, i + 1));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setHitIndex((i) => Math.max(0, i - 1));
    } else if (e.key === "Enter") {
      e.preventDefault();
      openHit(hits[hitIndex]);
    }
  };

  // The page being read stays on screen, dimmed, until the next one arrives.
  const shown = page;
  const error = pageError || contentsError;
  const loading = !!slug && !pageError && (!page || page.slug !== slug);
  const activeSection = reading ?? anchor;
  const outline = shown ? outlineHeadings(shown.headings) : [];

  return (
    <section
      ref={viewRef}
      className="docs-view"
      data-testid="docs-view"
      aria-label={t("docs.title")}
    >
      <header className="docs-header">
        <div className="docs-title-block">
          <h1 className="docs-title">{t("docs.title")}</h1>
          <p className="docs-subtitle">
            {contentsFetchedFor.current === locale && contents
              ? t("docs.subtitle", { version: contents.version })
              : t("docs.loading")}
          </p>
        </div>
        <div
          className="docs-header-search"
          ref={searchBoxRef}
          onBlur={(e) => {
            // Moving into the results keeps them; leaving the box closes them.
            if (
              !searchBoxRef.current?.contains(e.relatedTarget as Node | null)
            ) {
              setResultsOpen(false);
            }
          }}
        >
          <input
            ref={searchRef}
            className="docs-search"
            data-testid="docs-search"
            type="search"
            role="combobox"
            aria-autocomplete="list"
            aria-controls="docs-hits"
            aria-expanded={resultsOpen && !!hits && hits.length > 0}
            aria-activedescendant={
              resultsOpen && hits && hits.length > 0
                ? `docs-hit-${hitIndex}`
                : undefined
            }
            placeholder={t("docs.search.placeholder")}
            aria-label={t("docs.search.placeholder")}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setResultsOpen(true);
            }}
            onFocus={() => setResultsOpen(true)}
            onKeyDown={onSearchKey}
          />
          {query ? null : (
            <kbd className="docs-search-kbd" aria-hidden="true">
              /
            </kbd>
          )}
          {resultsOpen && query.trim() && hits !== null ? (
            <div className="docs-search-results">
              {hits.length === 0 ? (
                <p className="docs-empty" data-testid="docs-search-empty">
                  {t("docs.search.empty")}
                </p>
              ) : (
                <ul
                  className="docs-hits"
                  id="docs-hits"
                  role="listbox"
                  data-testid="docs-hits"
                  aria-label={t("docs.search.label")}
                >
                  {hits.map((h, i) => (
                    <li key={`${h.slug}#${h.anchor || ""}`} role="presentation">
                      <a
                        id={`docs-hit-${i}`}
                        role="option"
                        aria-selected={i === hitIndex}
                        href={appNavHrefDocs(h.slug, h.anchor)}
                        className={`docs-hit${i === hitIndex ? " is-selected" : ""}`}
                        title={snippetText(h.snippet)}
                        onMouseEnter={() => setHitIndex(i)}
                        onClick={(ev) =>
                          sameTabInAppNavClick(ev, () => openHit(h))
                        }
                      >
                        <span className="docs-hit-title">
                          {h.title}
                          {h.heading ? (
                            <span className="docs-hit-heading">
                              {" "}
                              › {h.heading}
                            </span>
                          ) : null}
                        </span>
                        <span className="docs-hit-snippet">
                          {(h.snippet ?? []).map((f, k) =>
                            f.hit ? (
                              <mark key={k}>{f.text}</mark>
                            ) : (
                              <span key={k}>{f.text}</span>
                            ),
                          )}
                        </span>
                      </a>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          ) : null}
        </div>
        <div className="docs-header-actions">
          {shown && props.onAsk ? (
            <button
              type="button"
              className="docs-ask"
              data-testid="docs-ask"
              disabled={loading}
              title={
                selection
                  ? t("docs.ask.selectionTitle")
                  : t("docs.ask.pageTitle")
              }
              // Keep the selection the reader made: a click would clear it.
              onMouseDown={(e) => e.preventDefault()}
              onClick={ask}
            >
              {selection ? t("docs.ask.selection") : t("docs.ask.page")}
            </button>
          ) : null}
          {props.headerSlot}
          {props.onClose ? (
            <button
              type="button"
              className="sessions-close"
              data-testid="docs-close"
              aria-label={t("docs.close")}
              title={t("docs.close")}
              onClick={props.onClose}
            >
              ×
            </button>
          ) : null}
        </div>
      </header>

      <div className="docs-body" ref={bodyRef}>
        {error ? (
          <p className="docs-error" data-testid="docs-error" role="alert">
            {t("docs.error", { message: error })}{" "}
            <button
              type="button"
              data-testid="docs-retry"
              disabled={pagePending || contentsPending}
              onClick={() => {
                if (pageError) {
                  setPageReloadKey((v) => v + 1);
                }
                if (contentsError) {
                  setContentsReloadKey((v) => v + 1);
                }
              }}
            >
              {t("docs.retry")}
            </button>
          </p>
        ) : null}

        <div className="docs-layout">
          <aside className={`docs-sidebar${tocOpen ? " is-open" : ""}`}>
            <button
              type="button"
              className="docs-toc-toggle"
              aria-expanded={tocOpen}
              onClick={() => setTocOpen((v) => !v)}
            >
              <span>{t("docs.toc.label")}</span>
              <Chevron pointing="down" open={tocOpen} />
            </button>
            <nav
              className="docs-toc"
              aria-label={t("docs.toc.label")}
              data-testid="docs-toc"
            >
              {contentsFetchedFor.current === locale &&
                contents?.groups.map((g) => (
                  <div key={g.id} className="docs-toc-group">
                    <div className="docs-toc-group-title">{g.title}</div>
                    <ul>
                      {g.pages.map((p) => (
                        <li key={p.slug}>
                          <a
                            href={appNavHrefDocs(p.slug)}
                            className={`docs-toc-page${p.slug === slug ? " is-active" : ""}`}
                            aria-current={p.slug === slug ? "page" : undefined}
                            title={p.summary}
                            onClick={(ev) =>
                              sameTabInAppNavClick(ev, () => onOpen(p.slug))
                            }
                          >
                            {p.title}
                          </a>
                        </li>
                      ))}
                    </ul>
                  </div>
                ))}
            </nav>
          </aside>

          <article
            className={`docs-article${loading ? " is-loading" : ""}`}
            ref={articleRef}
            data-testid="docs-article"
            aria-busy={loading || pagePending}
            onClick={(e) => {
              // An image of the page opens over everything, to be zoomed.
              const img = (e.target as HTMLElement).closest?.("img");
              if (img && articleRef.current?.contains(img)) {
                setLightbox({
                  src: img.getAttribute("src") || "",
                  alt: img.getAttribute("alt") || "",
                });
              }
            }}
          >
            {shown ? (
              <>
                <p className="docs-breadcrumb">
                  <span>
                    {shown.group.title} › {shown.title}
                  </span>
                  <a
                    className="docs-site-link"
                    href={shown.url}
                    target="_blank"
                    rel="noreferrer noopener"
                    title={t("docs.site.title")}
                  >
                    {t("docs.site.label")} ↗
                  </a>
                </p>
                {/* A fresh tree per page: the heading links added to it are
                  never left on a heading of the next page. */}
                <Markdown key={shown.slug} text={shown.markdown} />
                <nav className="docs-pager" aria-label={t("docs.pager.label")}>
                  {shown.prev ? (
                    <a
                      href={appNavHrefDocs(shown.prev.slug)}
                      className="docs-pager-link docs-pager-prev"
                      data-testid="docs-prev"
                      onClick={(ev) =>
                        sameTabInAppNavClick(ev, () => onOpen(shown.prev!.slug))
                      }
                    >
                      <span className="docs-pager-dir">
                        {t("docs.pager.prev")}
                      </span>
                      <span className="docs-pager-title">
                        {shown.prev.title}
                      </span>
                    </a>
                  ) : (
                    <span />
                  )}
                  {shown.next ? (
                    <a
                      href={appNavHrefDocs(shown.next.slug)}
                      className="docs-pager-link docs-pager-next"
                      data-testid="docs-next"
                      onClick={(ev) =>
                        sameTabInAppNavClick(ev, () => onOpen(shown.next!.slug))
                      }
                    >
                      <span className="docs-pager-dir">
                        {t("docs.pager.next")}
                      </span>
                      <span className="docs-pager-title">
                        {shown.next.title}
                      </span>
                    </a>
                  ) : null}
                </nav>
              </>
            ) : error ? null : (
              <p className="docs-empty">{t("docs.loading")}</p>
            )}
          </article>

          {outline.length > 0 ? (
            <aside
              className={`docs-outline${outlineOpen ? " is-open" : ""}`}
              aria-label={t("docs.outline.label")}
            >
              <button
                type="button"
                className="docs-outline-toggle"
                data-testid="docs-outline-toggle"
                aria-expanded={outlineOpen}
                onClick={() => setOutlineOpen((v) => !v)}
              >
                <span>{t("docs.outline.label")}</span>
                <Chevron pointing="down" open={outlineOpen} />
              </button>
              <div className="docs-outline-title">
                {t("docs.outline.label")}
              </div>
              <ul>
                {outline.map((h) => (
                  <li key={h.anchor} className={`docs-outline-l${h.level}`}>
                    <a
                      href={appNavHrefDocs(shown!.slug, h.anchor)}
                      className={
                        h.anchor === activeSection ? "is-active" : undefined
                      }
                      aria-current={
                        h.anchor === activeSection ? "location" : undefined
                      }
                      onClick={(ev) =>
                        sameTabInAppNavClick(ev, () => {
                          setOutlineOpen(false);
                          onOpen(shown!.slug, h.anchor);
                        })
                      }
                    >
                      {h.text}
                    </a>
                  </li>
                ))}
              </ul>
            </aside>
          ) : null}
        </div>
      </div>
      {lightbox ? (
        <ImageLightbox
          src={lightbox.src}
          alt={lightbox.alt}
          onClose={() => setLightbox(null)}
        />
      ) : null}
    </section>
  );
}
