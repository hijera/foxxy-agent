// Smoke renders of the three pages in both languages, against the data build-data.mjs baked
// (`npm run data:offline` in CI).
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Page } from "../src/app/Shell";
import { Landing } from "../src/pages/Landing";
import { Changelog } from "../src/pages/Changelog";
import { Compare } from "../src/pages/Compare";
import { changelog, release } from "../src/app/data";
import { compare } from "../src/app/compare";
import en from "../src/i18n/en.json";
import ru from "../src/i18n/ru.json";

afterEach(() => {
  cleanup();
  localStorage.clear();
  document.documentElement.lang = "en";
  delete document.documentElement.dataset.theme;
});

function renderPage(lang: "en" | "ru", page: "landing" | "compare" | "changelog") {
  document.documentElement.lang = lang;
  document.documentElement.dataset.theme = "dark";
  const content = page === "landing" ? <Landing /> : page === "compare" ? <Compare /> : <Changelog />;
  return render(<Page page={page}>{content}</Page>);
}

describe.each(["en", "ru"] as const)("pages in %s", (lang) => {
  const m = lang === "en" ? en : ru;

  it("renders the landing page with a download link per package", () => {
    renderPage(lang, "landing");
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("FoxxyCode");
    expect(document.querySelector(".site-header .brand-name")?.textContent).toBe("FoxxyCode");
    expect(screen.getByRole("img", { name: m.hero.office }).getAttribute("src")).toContain("foxxy-office");
    expect(screen.getByRole("link", { name: m.hero.primary }).getAttribute("href")).toBe("#install");
    expect(screen.getByRole("link", { name: m.hero.secondary }).getAttribute("href")).toBe("#demos");
    expect(screen.getByRole("tab", { selected: true }).textContent).toBe(m.demos.tabs.desktop);
    expect(document.querySelectorAll("#install details")).toHaveLength(4);
    expect(document.querySelector(".site-header .brand-mark--dark")?.getAttribute("src")).toContain(
      "foxxy-agent-logo-dark",
    );
    expect(document.querySelector(".site-header .brand-mark--light")?.getAttribute("src")).toContain(
      "foxxy-agent-logo.svg",
    );
    for (const download of Object.values(release.downloads)) {
      if (download) expect(document.querySelector(`a[href="${download.url}"]`)).not.toBeNull();
    }
    expect(screen.getAllByText(release.intellijRepositoryUrl).length).toBeGreaterThan(0);
    expect(document.querySelector('a[href="https://coddy.dev"]')).not.toBeNull();
    expect(document.title).toBe(m.meta.landing.title);
  });

  it("renders every changelog version", () => {
    renderPage(lang, "changelog");
    for (const version of changelog.versions) {
      expect(screen.getByRole("heading", { level: 2, name: version.version })).toBeTruthy();
    }
  });

  it("renders one row per harness in every comparison table", () => {
    renderPage(lang, "compare");
    expect(document.querySelector(".compare-head .lead")?.textContent).toContain(String(compare.harnesses.length));
    const tables = document.querySelectorAll("table.compare-table");
    expect(tables.length).toBe(compare.tables.length);
    tables.forEach((table) => {
      expect(table.querySelectorAll("tbody tr").length).toBe(compare.harnesses.length);
    });
  });
});

describe("header controls", () => {
  it("switch the language and the theme and remember both", () => {
    renderPage("en", "landing");
    fireEvent.click(screen.getByRole("button", { name: "RU" }));
    expect(document.documentElement.lang).toBe("ru");
    expect(screen.getByText(ru.hero.subtitle)).toBeTruthy();
    expect(localStorage.getItem("foxxy-site-lang")).toBe("ru");

    fireEvent.click(screen.getByRole("button", { name: ru.nav.toLight }));
    expect(document.documentElement.dataset.theme).toBe("light");
    expect(localStorage.getItem("foxxy-site-theme")).toBe("light");
    const office = screen.getByRole("img", { name: ru.hero.office });
    expect(office.getAttribute("src")).toContain("foxxy-office-light");
    fireEvent.click(screen.getByRole("button", { name: ru.nav.toDark }));
    expect(office.getAttribute("src")).toContain("foxxy-office.webp");
  });
});
