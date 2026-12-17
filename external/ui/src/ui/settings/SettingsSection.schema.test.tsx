import React from "react";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, test } from "vitest";
import uiSchema from "../i18n/__fixtures__/ui-schema.json";
import { SchemaForm, type JsonSchema } from "./SchemaForm";
import { SettingsSection } from "./SettingsSection";
import { settingsFormDirty } from "./settingsDirty";
import { deriveSettingsSections } from "./settingsSections";

afterEach(cleanup);

const schema = uiSchema as JsonSchema;

function Toolsets() {
  const [doc, setDoc] = React.useState<Record<string, unknown>>({});
  const section = deriveSettingsSections(schema).find(
    (s) => s.id === "toolsets",
  )!;
  return (
    <SettingsSection
      section={section}
      schema={schema}
      doc={doc}
      setDoc={setDoc}
    />
  );
}

test("the published schema lets a user create and reopen a named toolset", () => {
  render(<Toolsets />);
  fireEvent.click(screen.getByTestId("settings-master-add"));
  fireEvent.change(screen.getByLabelText("Name"), {
    target: { value: "coding" },
  });
  fireEvent.click(screen.getByTestId("settings-detail-back"));
  const row = screen.getByTestId("settings-master-item-0");
  expect(row.textContent).toBe("coding");
  fireEvent.click(row);
  expect(screen.getByDisplayValue("coding")).toBeTruthy();
});

test.each([
  ["tools.canvas.enable", "Enabled"],
  ["tools.canvas.allow_cdn", "Allow common CDNs"],
  ["compaction.auto_enable", "Automatic compaction"],
])("%s starts on and switching it off counts as an edit", (path, label) => {
  const keys = path.split(".");
  const field = keys.pop()!;
  const section = keys.reduce((s, key) => s.properties![key]!, schema);
  let edited: Record<string, unknown> = {};
  render(
    <SchemaForm
      schema={section}
      value={{}}
      onChange={(v) => {
        edited = v;
      }}
    />,
  );
  const toggle = screen.getByRole("switch", { name: label });
  expect(toggle.getAttribute("aria-checked")).toBe("true");
  fireEvent.click(toggle);
  expect(edited[field]).toBe(false);
  const doc = keys.reduceRight((value, key) => ({ [key]: value }), edited);
  expect(settingsFormDirty({}, doc, schema)).toBe(true);
});
