import { expect, it } from "vitest";
import { docsCommandOpensPage } from "./docsCommand";

it("opens a localized page by its exact English title", () => {
  expect(
    docsCommandOpensPage("Operating modes", "Режимы работы", "Operating modes"),
  ).toBe(true);
});
