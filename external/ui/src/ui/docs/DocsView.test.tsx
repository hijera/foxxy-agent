import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DocsView } from "./DocsView";
import { I18nProvider } from "../i18n/I18nProvider";
import { setLocale } from "../i18n/i18n";
import { focusAt, scrollToKeep } from "../components/ImageLightbox";
import { docsCommandOpensPage, parseDocsCommand } from "./docsCommand";
import {
  askDraftFor,
  assignHeadingIds,
  outlineHeadings,
  sectionAnchorAt,
} from "./docsReader";

const contents = {
  object: "foxxycode.docs",
  version: "1.2.3",
  groups: [
    {
      id: "features",
      title: "Features",
      summary: "What it does.",
      pages: [
        { slug: "features/modes", title: "Operating modes", summary: "Modes." },
        {
          slug: "features/mentions",
          title: "Mentions",
          summary: "At mentions.",
        },
      ],
    },
  ],
};

const mentionsPage = {
  object: "foxxycode.docs_page",
  version: "1.2.3",
  slug: "features/mentions",
  title: "Mentions",
  summary: "At mentions.",
  group: { id: "features", title: "Features" },
  anchor: "",
  markdown:
    "# Mentions\n\nIntro text.\n\n![The picker](https://raw.githubusercontent.com/x/y/main/docs/assets/p.png)\n\n## What a prompt can mention\n\nFiles and [modes](foxxycode:features/modes#agent).\n\n```bash\n# not a heading\n```\n\n### Line ranges\n\nRanges.\n\n## Completion\n\nThe picker.\n",
  headings: [
    { level: 1, text: "Mentions", anchor: "mentions" },
    {
      level: 2,
      text: "What a prompt can mention",
      anchor: "what-a-prompt-can-mention",
    },
    { level: 3, text: "Line ranges", anchor: "line-ranges" },
    { level: 2, text: "Completion", anchor: "completion" },
  ],
  prev: { slug: "features/modes", title: "Operating modes" },
  next: null,
  url: "https://hijera.github.io/foxxy-agent/features/mentions.md",
};

const hits = [
  {
    slug: "features/mentions",
    title: "Mentions",
    group: "Features",
    anchor: "completion",
    heading: "Completion",
    snippet: [{ text: "The " }, { text: "picker", hit: true }, { text: "." }],
  },
];

function stubFetch() {
  return vi.fn(async (input: RequestInfo | URL) => {
    const url = String(input);
    const json = (body: unknown, status = 200) =>
      new Response(JSON.stringify(body), {
        status,
        headers: { "Content-Type": "application/json" },
      });
    if (url === "/foxxycode/docs" || url.startsWith("/foxxycode/docs?")) {
      return json(contents);
    }
    if (url.startsWith("/foxxycode/docs/page?ref=features%2Fmentions")) {
      return json(mentionsPage);
    }
    if (url.startsWith("/foxxycode/docs/page")) {
      return json({ error: { message: "no documentation page" } }, 404);
    }
    if (url.startsWith("/foxxycode/docs/search?q=picker")) {
      return json({ object: "foxxycode.docs_search", hits });
    }
    return json({ hits: [] });
  });
}

beforeEach(() => {
  vi.stubGlobal("fetch", stubFetch());
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("DocsView", () => {
  it("opens the first page of the contents when no page is named", async () => {
    const onOpen = vi.fn();
    render(<DocsView slug={null} anchor={null} onOpen={onOpen} />);
    await waitFor(() =>
      expect(onOpen).toHaveBeenCalledWith("features/modes", null, {
        replace: true,
      }),
    );
    // The version alone under the title: where the pages come from goes without saying.
    expect(await screen.findByText("FoxxyCode 1.2.3")).toBeTruthy();
  });

  it("shows a page with its contents, sections, neighbours and working links", async () => {
    const onOpen = vi.fn();
    render(<DocsView slug="features/mentions" anchor={null} onOpen={onOpen} />);
    await screen.findByText("Intro text.");
    // The contents mark the page being read.
    const active = screen.getByText("Mentions", { selector: ".docs-toc-page" });
    expect(active.getAttribute("aria-current")).toBe("page");
    // Headings carry the anchors the server computed; a # line in code is not one.
    expect(document.getElementById("what-a-prompt-can-mention")?.tagName).toBe(
      "H2",
    );
    expect(document.getElementById("line-ranges")?.tagName).toBe("H3");
    expect(document.getElementById("completion")?.tagName).toBe("H2");
    // A link to another page opens it in the reader.
    expect(screen.getByText("modes").closest("a")?.getAttribute("href")).toBe(
      "#/docs/features/modes#agent",
    );
    // The page before it; there is none after.
    fireEvent.click(screen.getByTestId("docs-prev"));
    expect(onOpen).toHaveBeenCalledWith("features/modes");
    expect(screen.queryByTestId("docs-next")).toBeNull();
    // On this page lists the sections two levels deep.
    const outline = document.querySelector(".docs-outline");
    expect(outline?.textContent).toContain("Line ranges");
    expect(outline?.textContent).not.toContain("Mentions");
  });

  it("hands the header the width of the body's scrollbar", async () => {
    const callbacks: Array<() => void> = [];
    vi.stubGlobal(
      "ResizeObserver",
      class {
        private readonly fire: () => void;
        constructor(cb: ResizeObserverCallback) {
          this.fire = () => cb([], this as unknown as ResizeObserver);
        }
        observe() {
          callbacks.push(this.fire);
        }
        unobserve() {}
        disconnect() {}
      },
    );
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={() => {}} />,
    );
    await screen.findByText("Intro text.");
    const view = screen.getByTestId("docs-view");
    const body = view.querySelector(".docs-body") as HTMLElement;
    expect(view.style.getPropertyValue("--docs-scrollbar")).toBe("0px");
    // A classic scrollbar appears once the page is taller than the body.
    Object.defineProperty(body, "offsetWidth", {
      value: 1066,
      configurable: true,
    });
    Object.defineProperty(body, "clientWidth", {
      value: 1056,
      configurable: true,
    });
    callbacks.forEach((fire) => fire());
    await waitFor(() =>
      expect(view.style.getPropertyValue("--docs-scrollbar")).toBe("10px"),
    );
  });

  it("folds On this page into a button that a section link closes", async () => {
    const onOpen = vi.fn();
    render(<DocsView slug="features/mentions" anchor={null} onOpen={onOpen} />);
    await screen.findByText("Intro text.");
    const outline = document.querySelector(".docs-outline") as HTMLElement;
    const toggle = screen.getByTestId("docs-outline-toggle");
    expect(toggle.textContent).toContain("On this page");
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(outline.className).not.toContain("is-open");
    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(outline.className).toContain("is-open");
    // Going to a section is what the fold was opened for: it closes behind it.
    fireEvent.click(
      screen.getByText("Completion", { selector: ".docs-outline a" }),
    );
    expect(onOpen).toHaveBeenCalledWith("features/mentions", "completion");
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
  });

  it("searches as the query is typed and opens a hit at its section", async () => {
    const onOpen = vi.fn();
    render(<DocsView slug="features/mentions" anchor={null} onOpen={onOpen} />);
    await screen.findByText("Intro text.");
    const input = screen.getByTestId("docs-search");
    fireEvent.change(input, { target: { value: "picker" } });
    const list = await screen.findByTestId("docs-hits");
    expect(list.textContent).toContain("Mentions › Completion");
    expect(list.querySelector("mark")?.textContent).toBe("picker");
    // The hits hang under the search box in the header; the contents stay.
    expect(list.closest(".docs-header")).not.toBeNull();
    expect(screen.getByTestId("docs-toc")).toBeTruthy();
    expect(input.getAttribute("aria-activedescendant")).toBe("docs-hit-0");
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onOpen).toHaveBeenCalledWith("features/mentions", "completion");
    // Opening a hit folds the results away; focusing the box brings them back.
    expect(screen.queryByTestId("docs-hits")).toBeNull();
    fireEvent.focus(input);
    expect(screen.getByTestId("docs-hits")).toBeTruthy();
    fireEvent.keyDown(input, { key: "Escape" });
    expect(screen.queryByTestId("docs-hits")).toBeNull();
    expect((input as HTMLInputElement).value).toBe("");
  });

  it("asks for the documentation in the language of the interface", async () => {
    const fetchMock = stubFetch();
    vi.stubGlobal("fetch", fetchMock);
    const urls = () => fetchMock.mock.calls.map((c) => String(c[0]));
    setLocale("ru");
    try {
      render(
        <I18nProvider>
          <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />
        </I18nProvider>,
      );
      await screen.findByText("Intro text.");
      expect(urls()).toContain("/foxxycode/docs?lang=ru");
      expect(urls()).toContain(
        "/foxxycode/docs/page?ref=features%2Fmentions&lang=ru",
      );
      fireEvent.change(screen.getByTestId("docs-search"), {
        target: { value: "picker" },
      });
      await screen.findByTestId("docs-hits");
      expect(urls()).toContain(
        "/foxxycode/docs/search?q=picker&limit=20&lang=ru",
      );
      // A change of the interface's language reads the documentation again
      // in the new one: there is no switch of its own in the reader.
      act(() => {
        setLocale("en");
      });
      await waitFor(() => expect(urls()).toContain("/foxxycode/docs?lang=en"));
      await waitFor(() =>
        expect(urls()).toContain(
          "/foxxycode/docs/page?ref=features%2Fmentions&lang=en",
        ),
      );
    } finally {
      setLocale("en");
    }
  });

  it("keeps the folds and the place when the interface language changes", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      const json = (body: unknown) =>
        new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      if (url.startsWith("/foxxycode/docs/page")) {
        // The same page in the other language, told apart by its text.
        return json(
          url.includes("lang=ru")
            ? {
                ...mentionsPage,
                markdown: mentionsPage.markdown.replace(
                  "Intro text.",
                  "Intro text ru.",
                ),
              }
            : mentionsPage,
        );
      }
      return json(contents);
    });
    vi.stubGlobal("fetch", fetchMock);
    const urls = () => fetchMock.mock.calls.map((c) => String(c[0]));
    setLocale("en");
    try {
      const { rerender } = render(
        <I18nProvider>
          <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />
        </I18nProvider>,
      );
      await screen.findByText("Intro text.");
      const body = document.querySelector(".docs-body") as HTMLElement;
      const scrollTo = vi.fn();
      Object.defineProperty(body, "scrollTo", {
        value: scrollTo,
        configurable: true,
      });
      // The reader is into the page with both folds open.
      const tocToggle = document.querySelector(
        ".docs-toc-toggle",
      ) as HTMLElement;
      fireEvent.click(tocToggle);
      expect(tocToggle.getAttribute("aria-expanded")).toBe("true");
      const outlineToggle = screen.getByTestId("docs-outline-toggle");
      fireEvent.click(outlineToggle);
      expect(outlineToggle.getAttribute("aria-expanded")).toBe("true");
      act(() => {
        setLocale("ru");
      });
      // The page is read again in the new language ...
      await screen.findByText("Intro text ru.");
      expect(urls()).toContain(
        "/foxxycode/docs/page?ref=features%2Fmentions&lang=ru",
      );
      // ... and that is all: the folds stay open and the view is left alone.
      expect(tocToggle.getAttribute("aria-expanded")).toBe("true");
      expect(outlineToggle.getAttribute("aria-expanded")).toBe("true");
      expect(scrollTo).not.toHaveBeenCalled();
      // Going to a section is still a move; only a language reload keeps still.
      const heading = document.getElementById("completion") as HTMLElement;
      const scrollIntoView = vi.fn();
      Object.defineProperty(heading, "scrollIntoView", {
        value: scrollIntoView,
        configurable: true,
      });
      rerender(
        <I18nProvider>
          <DocsView
            slug="features/mentions"
            anchor="completion"
            onOpen={vi.fn()}
          />
        </I18nProvider>,
      );
      await waitFor(() => expect(scrollIntoView).toHaveBeenCalled());
    } finally {
      setLocale("en");
    }
  });

  it("scrolls to the anchor when returning from a failed page load", async () => {
    const scroll = vi.fn();
    const old = Object.getOwnPropertyDescriptor(
      HTMLElement.prototype,
      "scrollIntoView",
    );
    Object.defineProperty(HTMLElement.prototype, "scrollIntoView", {
      value: scroll,
      configurable: true,
    });
    try {
      const onOpen = vi.fn();
      const view = render(
        <DocsView
          slug="features/mentions"
          anchor="completion"
          onOpen={onOpen}
        />,
      );
      await screen.findByText("Intro text.");
      await waitFor(() => expect(scroll).toHaveBeenCalled());
      view.rerender(
        <DocsView slug="features/missing" anchor={null} onOpen={onOpen} />,
      );
      expect((await screen.findByTestId("docs-error")).textContent).toContain(
        "no documentation page",
      );
      scroll.mockClear();
      view.rerender(
        <DocsView
          slug="features/mentions"
          anchor="completion"
          onOpen={onOpen}
        />,
      );
      await screen.findByText("Intro text.");
      await waitFor(() => expect(scroll).toHaveBeenCalled());
    } finally {
      if (old)
        Object.defineProperty(HTMLElement.prototype, "scrollIntoView", old);
      else
        delete (HTMLElement.prototype as Partial<HTMLElement>).scrollIntoView;
    }
  });

  it("drops the page of another language when the read in the new one fails", async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      const json = (body: unknown, status = 200) =>
        new Response(JSON.stringify(body), {
          status,
          headers: { "Content-Type": "application/json" },
        });
      if (url.startsWith("/foxxycode/docs/page")) {
        // The English page arrived; the read in Russian fails.
        if (url.includes("lang=ru")) {
          return json({ error: { message: "no documentation page" } }, 404);
        }
        return json(mentionsPage);
      }
      return json(contents);
    });
    vi.stubGlobal("fetch", fetchMock);
    setLocale("en");
    try {
      render(
        <I18nProvider>
          <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />
        </I18nProvider>,
      );
      await screen.findByText("Intro text.");
      act(() => {
        setLocale("ru");
      });
      expect((await screen.findByTestId("docs-error")).textContent).toContain(
        "no documentation page",
      );
      // The old-language article is not authoritative content beside the
      // error: with the re-read failed, the reader gets the error alone.
      expect(screen.queryByText("Intro text.")).toBeNull();
    } finally {
      setLocale("en");
    }
  });

  it("lists a hit whose section has no text of its own", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        const body = url.startsWith("/foxxycode/docs/search")
          ? {
              hits: [
                {
                  slug: "features/mentions",
                  title: "Mentions",
                  group: "Features",
                  anchor: "completion",
                  heading: "Completion",
                  snippet: null,
                },
              ],
            }
          : url === "/foxxycode/docs" || url.startsWith("/foxxycode/docs?")
            ? contents
            : mentionsPage;
        return new Response(JSON.stringify(body), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    await screen.findByText("Intro text.");
    fireEvent.change(screen.getByTestId("docs-search"), {
      target: { value: "completion" },
    });
    expect((await screen.findByTestId("docs-hits")).textContent).toContain(
      "Mentions › Completion",
    );
  });

  it("says when a search finds nothing", async () => {
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    await screen.findByText("Intro text.");
    fireEvent.change(screen.getByTestId("docs-search"), {
      target: { value: "zzz" },
    });
    expect(await screen.findByTestId("docs-search-empty")).toBeTruthy();
  });

  it("asks the agent about the page with the page mentioned", async () => {
    const onAsk = vi.fn();
    render(
      <DocsView
        slug="features/mentions"
        anchor="completion"
        onOpen={vi.fn()}
        onAsk={onAsk}
      />,
    );
    await screen.findByText("Intro text.");
    const ask = screen.getByTestId("docs-ask");
    expect(ask.textContent).toBe("Ask the agent");
    fireEvent.click(ask);
    expect(onAsk).toHaveBeenCalledWith(
      "@foxxycode:features/mentions#completion ",
    );
  });

  it("opens an image in a modal that zooms, and closes it", async () => {
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    await screen.findByText("Intro text.");
    fireEvent.click(screen.getByAltText("The picker"));
    const dialog = screen.getByRole("dialog");
    expect(dialog.getAttribute("aria-modal")).toBe("true");
    expect(dialog.textContent).toContain("The picker");
    const img = dialog.querySelector("img")!;
    expect(img.getAttribute("src")).toBe(
      "https://raw.githubusercontent.com/x/y/main/docs/assets/p.png",
    );
    expect(dialog.getAttribute("data-zoom")).toBe("fit");
    // Fitted, the level is an icon; zoomed, the percentage. Both put the image back to fit.
    const level = screen.getByTestId("docs-lightbox-fit");
    expect(level.textContent).toBe("");
    expect(level.querySelector("svg")).not.toBeNull();
    expect(level.getAttribute("aria-label")).toBe("Fit to the window (0)");
    fireEvent.click(screen.getByTestId("docs-lightbox-zoom-in"));
    expect(dialog.getAttribute("data-zoom")).toBe("1");
    expect(level.textContent).toBe("100%");
    expect(level.getAttribute("aria-label")).toBe(
      "100%, Fit to the window (0)",
    );
    fireEvent.click(img);
    expect(dialog.getAttribute("data-zoom")).toBe("fit");
    fireEvent.click(img);
    expect(dialog.getAttribute("data-zoom")).toBe("2");
    fireEvent.keyDown(dialog, { key: "Escape" });
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("has no ask button where there is no chat to start", async () => {
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    await screen.findByText("Intro text.");
    expect(screen.queryByTestId("docs-ask")).toBeNull();
  });

  it("reports a page the server does not have", async () => {
    render(<DocsView slug="features/nowhere" anchor={null} onOpen={vi.fn()} />);
    expect((await screen.findByTestId("docs-error")).textContent).toContain(
      "no documentation page",
    );
  });
});

describe("/docs in the composer", () => {
  it("is the command alone or with an argument, nothing else", () => {
    expect(parseDocsCommand("/docs")).toBe("");
    expect(parseDocsCommand("  /docs   telegram proxy  ")).toBe(
      "telegram proxy",
    );
    expect(parseDocsCommand("/docs\nfeatures/mentions")).toBe(
      "features/mentions",
    );
    expect(parseDocsCommand("/docsify")).toBeNull();
    expect(parseDocsCommand("see /docs")).toBeNull();
    expect(parseDocsCommand("/doc")).toBeNull();
  });

  it("opens a page named by its address or its title, and searches anything else", () => {
    // The console's rule: a reference, or the exact title of the page it found.
    expect(
      docsCommandOpensPage("features/mentions#completion", "Mentions"),
    ).toBe(true);
    expect(
      docsCommandOpensPage("foxxycode:features/modes", "Operating modes"),
    ).toBe(true);
    expect(docsCommandOpensPage("operating MODES", "Operating modes")).toBe(
      true,
    );
    expect(docsCommandOpensPage("mentions", "Mentions")).toBe(true);
    expect(docsCommandOpensPage("proxy", "Telegram gateway")).toBe(false);
  });

  it("shows the search it was given in the reader", async () => {
    render(
      <DocsView
        slug="features/mentions"
        anchor={null}
        onOpen={vi.fn()}
        searchSeed={{ query: "picker", nonce: 1 }}
      />,
    );
    const box = (await screen.findByRole("combobox")) as HTMLInputElement;
    await waitFor(() => expect(box.value).toBe("picker"));
    expect(await screen.findByTestId("docs-hits")).toBeTruthy();
  });
});

describe("ImageLightbox zoom", () => {
  const stage = { left: 0, top: 50, width: 1000, height: 800 };

  it("keeps the point clicked under the pointer", () => {
    // Fitted: a 1000x500 image centred in the stage, clicked a quarter in.
    const fitted = { left: 0, top: 200, width: 1000, height: 500 };
    const focus = focusAt(stage, fitted, 250, 325);
    expect(focus).toEqual({ fx: 0.25, fy: 0.25, vx: 250, vy: 275 });
    // Doubled: the image now starts at the stage's padding, unscrolled.
    const zoomed = { left: 24, top: 50, width: 2000, height: 1000 };
    const to = scrollToKeep(focus, stage, zoomed, { left: 0, top: 0 });
    expect(to).toEqual({ left: 274, top: 0 });
    // Scrolled there, the point clicked is back under the pointer.
    expect(zoomed.left - to.left + 0.25 * zoomed.width).toBe(250 + stage.left);
  });

  it("keeps the middle of the view for the keys and the buttons", () => {
    const img = { left: -500, top: -100, width: 3000, height: 1500 };
    const focus = focusAt(stage, img);
    expect(focus.vx).toBe(500);
    expect(focus.vy).toBe(400);
    expect(focus.fx).toBeCloseTo(1000 / 3000);
    // One step out from 3x to 2x, drawn from the top-left of the content.
    const out = { left: 24 - 600, top: 50 - 200, width: 2000, height: 1000 };
    const to = scrollToKeep(focus, stage, out, { left: 600, top: 200 });
    expect(to.left).toBeCloseTo(24 + 2000 / 3 - 500);
  });

  it("never scrolls before the start", () => {
    const img = { left: 0, top: 50, width: 100, height: 100 };
    expect(
      scrollToKeep(focusAt(stage, img, 0, 50), stage, img, { left: 0, top: 0 }),
    ).toEqual({
      left: 0,
      top: 0,
    });
  });
});

describe("docsReader", () => {
  it("quotes the selection above the mention of the section", () => {
    expect(askDraftFor("features/mentions", null, "")).toBe(
      "@foxxycode:features/mentions ",
    );
    expect(
      askDraftFor("features/mentions", "completion", "line one\n\nline two "),
    ).toBe(
      "> line one\n>\n> line two\n\n@foxxycode:features/mentions#completion ",
    );
  });

  it("keeps the sections two levels deep for the outline", () => {
    expect(
      outlineHeadings([
        { level: 1, text: "T", anchor: "t" },
        { level: 2, text: "A", anchor: "a" },
        { level: 4, text: "D", anchor: "d" },
        { level: 3, text: "B", anchor: "b" },
      ]).map((h) => h.anchor),
    ).toEqual(["a", "b"]);
  });

  it("pairs headings by level and text, so one the server does not count shifts nothing", () => {
    const root = document.createElement("div");
    // The quote's heading is drawn by the renderer but is not a heading of the page.
    root.innerHTML =
      "<h1>Title</h1><blockquote><h2>Quoted</h2></blockquote><h2>Real <code>x</code> one</h2><h3>Sub</h3>";
    assignHeadingIds(root, [
      { level: 1, text: "Title", anchor: "title" },
      { level: 2, text: "Real x one", anchor: "real-x-one" },
      { level: 3, text: "Sub", anchor: "sub" },
    ]);
    const ids = Array.from(root.querySelectorAll("h1, h2, h3")).map(
      (el) => el.id,
    );
    expect(ids).toEqual(["title", "", "real-x-one", "sub"]);
  });

  it("finds the section a node sits in", () => {
    const root = document.createElement("div");
    root.innerHTML =
      '<p id="p0">top</p><h2 id="a">A</h2><p id="p1">one</p><h3 id="b">B</h3><p id="p2">two</p>';
    const text = (id: string) => root.querySelector(`#${id}`)!.firstChild!;
    expect(sectionAnchorAt(root, text("p0"))).toBeNull();
    expect(sectionAnchorAt(root, text("p1"))).toBe("a");
    expect(sectionAnchorAt(root, text("p2"))).toBe("b");
    expect(sectionAnchorAt(root, root.querySelector("#a")!.firstChild!)).toBe(
      "a",
    );
  });

  it("canonicalizes a localized section URL before scrolling and navigating", async () => {
    const onOpen = vi.fn();
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      const body = url.startsWith("/foxxycode/docs/page")
        ? { ...mentionsPage, anchor: "completion" }
        : contents;
      return new Response(JSON.stringify(body), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    });
    vi.stubGlobal("fetch", fetchMock);
    const { rerender } = render(
      <DocsView
        slug="features/mentions"
        anchor="автодополнение"
        onOpen={onOpen}
      />,
    );
    await screen.findByText("Intro text.");
    await waitFor(() =>
      expect(onOpen).toHaveBeenCalledWith("features/mentions", "completion", {
        replace: true,
      }),
    );
    const pageURL = fetchMock.mock.calls
      .map((call) => String(call[0]))
      .find((url) => url.includes("/foxxycode/docs/page"));
    expect(pageURL).toContain(
      "ref=features%2Fmentions%23%D0%B0%D0%B2%D1%82%D0%BE%D0%B4%D0%BE%D0%BF%D0%BE%D0%BB%D0%BD%D0%B5%D0%BD%D0%B8%D0%B5",
    );
    const scroll = vi.fn();
    const old = Object.getOwnPropertyDescriptor(
      HTMLElement.prototype,
      "scrollIntoView",
    );
    Object.defineProperty(HTMLElement.prototype, "scrollIntoView", {
      value: scroll,
      configurable: true,
    });
    try {
      rerender(
        <DocsView
          slug="features/mentions"
          anchor="completion"
          onOpen={onOpen}
        />,
      );
      await waitFor(() => expect(scroll).toHaveBeenCalled());
    } finally {
      if (old) {
        Object.defineProperty(HTMLElement.prototype, "scrollIntoView", old);
      } else {
        delete (HTMLElement.prototype as Partial<HTMLElement>).scrollIntoView;
      }
    }
  });

  it("does not accept hits from an older query", async () => {
    const onOpen = vi.fn();
    render(<DocsView slug="features/mentions" anchor={null} onOpen={onOpen} />);
    await screen.findByText("Intro text.");
    const input = screen.getByTestId("docs-search");
    fireEvent.change(input, { target: { value: "picker" } });
    await screen.findByTestId("docs-hits");
    fireEvent.change(input, { target: { value: "modes" } });
    expect(screen.queryByTestId("docs-hits")).toBeNull();
    fireEvent.keyDown(input, { key: "Enter" });
    expect(onOpen).not.toHaveBeenCalled();
  });

  it("retries a failed page and leaves the loading state", async () => {
    let calls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.startsWith("/foxxycode/docs/page")) {
          calls++;
          if (calls === 1) {
            return new Response(
              JSON.stringify({ error: { message: "temporary" } }),
              {
                status: 500,
                headers: { "Content-Type": "application/json" },
              },
            );
          }
        }
        return new Response(
          JSON.stringify(
            url.startsWith("/foxxycode/docs/page") ? mentionsPage : contents,
          ),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }),
    );
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    expect((await screen.findByTestId("docs-error")).textContent).toContain(
      "temporary",
    );
    expect(screen.getByTestId("docs-article").getAttribute("aria-busy")).toBe(
      "false",
    );
    fireEvent.click(screen.getByTestId("docs-retry"));
    await screen.findByText("Intro text.");
    expect(screen.queryByTestId("docs-error")).toBeNull();
    expect(calls).toBe(2);
  });

  it("retries failed contents as well as the page", async () => {
    let contentsCalls = 0;
    let pageCalls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        const isContents =
          url === "/foxxycode/docs" || url.startsWith("/foxxycode/docs?");
        if (isContents) {
          contentsCalls++;
        }
        if (url.startsWith("/foxxycode/docs/page")) {
          pageCalls++;
        }
        const body = isContents ? contents : mentionsPage;
        return new Response(
          JSON.stringify(
            isContents && contentsCalls === 1
              ? { error: { message: "contents temporary" } }
              : body,
          ),
          {
            status: isContents && contentsCalls === 1 ? 500 : 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }),
    );
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    expect((await screen.findByTestId("docs-error")).textContent).toContain(
      "contents temporary",
    );
    fireEvent.click(screen.getByTestId("docs-retry"));
    await waitFor(() => expect(contentsCalls).toBe(2));
    expect(screen.queryByTestId("docs-error")).toBeNull();
    expect(screen.getByText("FoxxyCode 1.2.3")).toBeTruthy();
    expect(pageCalls).toBe(1);
  });

  it("recomputes the active outline section after a language reload", async () => {
    setLocale("en");
    try {
      const { rerender } = render(
        <I18nProvider>
          <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />
        </I18nProvider>,
      );
      await screen.findByText("Intro text.");
      await waitFor(() =>
        expect(
          document
            .querySelector(".docs-outline a.is-active")
            ?.getAttribute("aria-current"),
        ).toBe("location"),
      );
      act(() => setLocale("ru"));
      rerender(
        <I18nProvider>
          <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />
        </I18nProvider>,
      );
      await waitFor(() =>
        expect(
          document
            .querySelector(".docs-outline a.is-active")
            ?.getAttribute("aria-current"),
        ).toBe("location"),
      );
    } finally {
      setLocale("en");
    }
  });

  it("refetches an anchored page when the interface language changes", async () => {
    setLocale("en");
    const russianPage = {
      ...mentionsPage,
      title: "Упоминания",
      markdown: "# Упоминания\n\nРусский текст.\n",
    };
    let russianPageCalls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("/docs/page") && url.includes("lang=ru")) {
          russianPageCalls++;
        }
        return new Response(
          JSON.stringify(
            url.includes("/docs/page") && url.includes("lang=ru")
              ? russianPage
              : url.includes("/docs/page")
                ? mentionsPage
                : contents,
          ),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }),
    );
    try {
      const { rerender } = render(
        <I18nProvider>
          <DocsView
            slug="features/mentions"
            anchor="completion"
            onOpen={vi.fn()}
          />
        </I18nProvider>,
      );
      await screen.findByText("Intro text.");
      act(() => setLocale("ru"));
      rerender(
        <I18nProvider>
          <DocsView
            slug="features/mentions"
            anchor="completion"
            onOpen={vi.fn()}
          />
        </I18nProvider>,
      );
      await screen.findByText("Русский текст.");
      expect(russianPageCalls).toBe(1);
    } finally {
      setLocale("en");
    }
  });

  it("does not canonicalize a previous section over a newer one", async () => {
    const onOpen = vi.fn();
    const page = { ...mentionsPage, anchor: "completion" };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        return new Response(
          JSON.stringify(
            url.includes("/foxxycode/docs/page") ? page : contents,
          ),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }),
    );
    const { rerender } = render(
      <DocsView slug="features/mentions" anchor="completion" onOpen={onOpen} />,
    );
    await screen.findByText("Intro text.");
    const scroll = vi.fn();
    const target = document.getElementById("line-ranges");
    if (!target) throw new Error("line-ranges heading is missing");
    target.scrollIntoView = scroll;
    rerender(
      <DocsView
        slug="features/mentions"
        anchor="line-ranges"
        onOpen={onOpen}
      />,
    );
    await waitFor(() => expect(scroll).toHaveBeenCalled());
    expect(onOpen).not.toHaveBeenCalledWith("features/mentions", "completion", {
      replace: true,
    });
  });

  it("falls back to the page when an anchored section no longer exists", async () => {
    let pageCalls = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("/docs/page")) pageCalls++;
        if (url.includes("ref=features%2Fmentions%23removed")) {
          return new Response(
            JSON.stringify({ error: { message: "missing section" } }),
            {
              status: 404,
              headers: { "Content-Type": "application/json" },
            },
          );
        }
        return new Response(
          JSON.stringify(url.includes("/page?") ? mentionsPage : contents),
          {
            status: 200,
            headers: { "Content-Type": "application/json" },
          },
        );
      }),
    );
    const onOpen = vi.fn((slug: string, anchor?: string | null) => {
      if (anchor === null) {
        view.rerender(<DocsView slug={slug} anchor={null} onOpen={onOpen} />);
      }
    });
    const view = render(
      <DocsView slug="features/mentions" anchor="removed" onOpen={onOpen} />,
    );
    await screen.findByText("Intro text.");
    expect(onOpen).toHaveBeenCalledWith("features/mentions", null, {
      replace: true,
    });
    await waitFor(() =>
      expect(screen.getByTestId("docs-article").getAttribute("aria-busy")).toBe(
        "false",
      ),
    );
    expect(pageCalls).toBe(2);
  });

  it("shows malformed successful responses as errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("not json", { status: 200 })),
    );
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    const error = await screen.findByRole("alert");
    expect(error.textContent).toContain("SyntaxError");
    expect(screen.getByTestId("docs-article").getAttribute("aria-busy")).toBe(
      "false",
    );
  });

  it("shows structurally invalid successful responses as errors", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        return new Response(
          JSON.stringify(url.includes("/docs/page") ? {} : contents),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }),
    );
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    expect((await screen.findByRole("alert")).textContent).toContain(
      "unreadable response",
    );
    expect(screen.getByTestId("docs-article").getAttribute("aria-busy")).toBe(
      "false",
    );
  });

  it("does not let an older page response replace newer navigation", async () => {
    const pending = new Map<string, (response: Response) => void>();
    const modesPage = {
      ...mentionsPage,
      slug: "features/modes",
      title: "Modes",
      markdown: "# Modes\n\nModes text.\n",
      headings: [{ level: 1, text: "Modes", anchor: "modes" }],
    };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.startsWith("/foxxycode/docs/page")) {
          const name = url.includes("features%2Fmentions")
            ? "mentions"
            : "modes";
          return new Promise<Response>((resolve) => pending.set(name, resolve));
        }
        return new Response(JSON.stringify(contents), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );
    const { rerender } = render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    rerender(<DocsView slug="features/modes" anchor={null} onOpen={vi.fn()} />);
    await waitFor(() => expect(pending.size).toBe(2));
    await act(async () => {
      pending.get("modes")?.(
        new Response(JSON.stringify(modesPage), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
      await Promise.resolve();
    });
    await screen.findByText("Modes text.");
    await act(async () => {
      pending.get("mentions")?.(
        new Response(JSON.stringify(mentionsPage), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
      await Promise.resolve();
    });
    await waitFor(() => expect(screen.queryByText("Intro text.")).toBeNull());
    expect(screen.getByText("Modes text.")).toBeTruthy();
  });

  it("clears pending state when navigation is satisfied by the loaded page", async () => {
    let resolveRemoved: ((response: Response) => void) | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("ref=features%2Fmentions%23removed")) {
          return new Promise<Response>((resolve) => {
            resolveRemoved = resolve;
          });
        }
        return new Response(
          JSON.stringify(url.includes("/docs/page") ? mentionsPage : contents),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }),
    );
    const { rerender } = render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    await screen.findByText("Intro text.");
    rerender(
      <DocsView slug="features/mentions" anchor="removed" onOpen={vi.fn()} />,
    );
    await waitFor(() => expect(resolveRemoved).toBeTypeOf("function"));
    rerender(
      <DocsView
        slug="features/mentions"
        anchor="completion"
        onOpen={vi.fn()}
      />,
    );
    await waitFor(() =>
      expect(screen.getByTestId("docs-article").getAttribute("aria-busy")).toBe(
        "false",
      ),
    );
    await act(async () => {
      resolveRemoved?.(
        new Response(JSON.stringify({ error: { message: "late" } }), {
          status: 500,
          headers: { "Content-Type": "application/json" },
        }),
      );
      await Promise.resolve();
    });
  });

  it("does not start an obsolete-anchor fallback after the hash moves", async () => {
    const previousHash = window.location.hash;
    window.history.replaceState(null, "", "#/docs/features/mentions#removed");
    let resolveAnchored: ((response: Response) => void) | undefined;
    let pageCalls = 0;
    const onOpen = vi.fn();
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.includes("/docs/page")) {
          pageCalls++;
          return new Promise<Response>((resolve) => {
            resolveAnchored = resolve;
          });
        }
        return new Response(JSON.stringify(contents), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );
    try {
      render(
        <DocsView slug="features/mentions" anchor="removed" onOpen={onOpen} />,
      );
      await waitFor(() => expect(resolveAnchored).toBeTypeOf("function"));
      window.history.replaceState(null, "", "#/docs/features/modes");
      await act(async () => {
        resolveAnchored?.(
          new Response(JSON.stringify({ error: { message: "missing" } }), {
            status: 404,
            headers: { "Content-Type": "application/json" },
          }),
        );
        await Promise.resolve();
      });
      expect(pageCalls).toBe(1);
      expect(onOpen).not.toHaveBeenCalled();
    } finally {
      window.history.replaceState(null, "", previousHash || "#/");
    }
  });

  it("validates contents and disables Retry while contents reload", async () => {
    let contentsCalls = 0;
    let resolveContents: ((response: Response) => void) | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.startsWith("/foxxycode/docs/page")) {
          return new Response(JSON.stringify(mentionsPage), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        contentsCalls++;
        if (contentsCalls === 1) {
          return new Response(JSON.stringify({}), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        return new Promise<Response>((resolve) => {
          resolveContents = resolve;
        });
      }),
    );
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    expect((await screen.findByRole("alert")).textContent).toContain(
      "unreadable response",
    );
    fireEvent.click(screen.getByTestId("docs-retry"));
    expect(screen.getByTestId("docs-retry")).toBeDisabled();
    fireEvent.click(screen.getByTestId("docs-retry"));
    expect(contentsCalls).toBe(2);
    await act(async () => {
      resolveContents?.(
        new Response(JSON.stringify(contents), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
      await Promise.resolve();
    });
    await screen.findByText("FoxxyCode 1.2.3");
    expect(screen.queryByTestId("docs-retry")).toBeNull();
  });

  it("disables Retry while a page retry is pending", async () => {
    let resolvePage: ((response: Response) => void) | undefined;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL) => {
        const url = String(input);
        if (url.startsWith("/foxxycode/docs/page")) {
          return new Promise<Response>((resolve) => {
            resolvePage = resolve;
          });
        }
        return new Response(JSON.stringify(contents), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        });
      }),
    );
    render(
      <DocsView slug="features/mentions" anchor={null} onOpen={vi.fn()} />,
    );
    expect(screen.getByTestId("docs-article").getAttribute("aria-busy")).toBe(
      "true",
    );
    await act(async () => {
      resolvePage?.(
        new Response(JSON.stringify({ error: { message: "temporary" } }), {
          status: 500,
          headers: { "Content-Type": "application/json" },
        }),
      );
      await Promise.resolve();
    });
    await screen.findByRole("alert");
    fireEvent.click(screen.getByTestId("docs-retry"));
    expect(screen.getByTestId("docs-retry")).toBeDisabled();
    expect(screen.getByTestId("docs-article").getAttribute("aria-busy")).toBe(
      "true",
    );
    await act(async () => {
      resolvePage?.(
        new Response(JSON.stringify(mentionsPage), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
      );
      await Promise.resolve();
    });
    await screen.findByText("Intro text.");
  });
});
