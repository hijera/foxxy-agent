import type { ChangeEvent, ReactNode } from "react";
import { Fragment, useId, useLayoutEffect, useRef, useState } from "react";
import { Chevron } from "../components/Chevron";

import { t } from "../i18n/i18n";
import { useT } from "../i18n/I18nProvider";
import { tSchemaEnumLabel, tSchemaText } from "../i18n/schemaStrings";
import { Combobox } from "./Combobox";
import { FieldLabel, LegendWithHint } from "./FieldHint";
import { providerApiKeyFieldPlaceholder } from "./providerApiKeyPlaceholder";
import {
  schemaFieldDesc,
  schemaFieldLabel,
  schemaFieldPlaceholder,
} from "./schemaI18n";
import { SETTINGS_REVEAL_EVENT } from "./settingsReveal";
import { ProxyUrlField } from "./ProxyUrlField";
import { SwitchField } from "./SwitchField";

/** Trash glyph (lucide trash-2 style) matching the Settings footer icons. */
export function IconTrash(props: { className?: string }) {
  return (
    <svg
      className={props.className}
      width="18"
      height="18"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.75"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden
    >
      <path d="M3 6h18" />
      <path d="M8 6V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
      <path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6" />
      <path d="M10 11v6M14 11v6" />
    </svg>
  );
}

/**
 * FieldOverride lets a caller replace the default control for a specific field.
 * `path` is the dotted key path relative to the SchemaForm root (array indices are
 * not included), e.g. `model` for the `model` field of a logical-model item, or
 * `model` for `agent.model` when the agent sub-schema is rendered as the root.
 * Return a node to render it instead of the default control, or null to fall back.
 *
 * `onChange` writes this field alone. `patchParent` merges several keys into the
 * object holding it in one update, which is how a custom control reaches a
 * sibling field it must keep in step (picking a model seeds `multimodal`).
 * Patching is a single write, so the edited field is never lost to a stale copy
 * of the row the way two chained onChange calls would lose it.
 */
export type FieldOverride = (ctx: {
  path: string;
  schema: JsonSchema;
  value: unknown;
  onChange: (v: unknown) => void;
  parentObj?: Record<string, unknown> | undefined;
  patchParent?: ((patch: Record<string, unknown>) => void) | undefined;
}) => ReactNode | null;

export type JsonSchema = {
  type?: string;
  title?: string;
  description?: string;
  default?: unknown;
  properties?: Record<string, JsonSchema>;
  /** false closes an object to its properties; a schema describes every value of a map. */
  additionalProperties?: boolean | JsonSchema;
  items?: JsonSchema;
  enum?: unknown[];
  minimum?: number;
  maximum?: number;
  pattern?: string;
  "x-foxxycode-property-order"?: string[];
  "x-foxxycode-provider-api-key-env-placeholder"?: boolean;
  "x-foxxycode-secret"?: boolean;
  /** A proxy URL: the password is hidden and an editor builds the URL (ProxyUrlField). */
  "x-foxxycode-proxy-url"?: boolean;
  /** Build tag this section's feature needs, e.g. "browser". Present regardless of
   * how the serving binary was built — it describes the feature, not the build. */
  "x-foxxycode-requires-build-tag"?: string;
  /** The serving binary was compiled WITHOUT the tag above, so nothing in this
   * section can take effect here. Set by the process serving the schema. */
  "x-foxxycode-build-tag-missing"?: boolean;
  /**
   * A credential the configuration document serves empty (a relay's tokens):
   * drawn as a password field, kept on save when left empty, replaced when
   * filled in.
   */
  writeOnly?: boolean;
  /** The sibling field that says whether a writeOnly value is set. */
  "x-foxxycode-configured"?: string;
  /** The document is a relay's settings form (config.RelayUISchemaMap). */
  "x-foxxycode-relay"?: boolean;
};

/**
 * configuredCount reads the sibling flag a write-only field names: true or a
 * count of values set (a relay's pairing tokens). Zero when nothing is set or
 * nothing says.
 */
function configuredCount(
  schema: JsonSchema,
  parentObj: Record<string, unknown> | undefined,
): number {
  const flag = schema["x-foxxycode-configured"];
  const v = flag && parentObj ? parentObj[flag] : undefined;
  if (typeof v === "number" && Number.isFinite(v)) {
    return Math.max(0, v);
  }
  return v === true ? 1 : 0;
}

export function entriesInSchemaOrder(
  props: Record<string, JsonSchema>,
  order: string[] | undefined,
): [string, JsonSchema][] {
  const keys = Object.keys(props);
  if (!order || order.length === 0) {
    return keys.sort().map((k) => [k, props[k]!]);
  }
  const seen = new Set<string>();
  const out: [string, JsonSchema][] = [];
  for (const k of order) {
    if (props[k] !== undefined) {
      out.push([k, props[k]!]);
      seen.add(k);
    }
  }
  for (const k of keys.sort()) {
    if (!seen.has(k)) {
      out.push([k, props[k]!]);
    }
  }
  return out;
}

function placeholderFromDefault(s: JsonSchema): string | undefined {
  if (s.default === undefined || s.default === null) {
    return undefined;
  }
  if (typeof s.default === "object") {
    return undefined;
  }
  return String(s.default);
}

/**
 * A map of plain values: an object with no properties of its own whose every
 * value is a string, such as tools.http_request.default_headers. Its keys are
 * the operator's, so the form edits it as rows of a name and a value.
 */
export function isStringMapSchema(s: JsonSchema): boolean {
  const values = s.additionalProperties;
  return (
    s.type === "object" &&
    s.properties === undefined &&
    typeof values === "object" &&
    values !== null &&
    values.type === "string"
  );
}

export function defaultForSchema(s: JsonSchema): unknown {
  if (s.default !== undefined) {
    if (s.type === "array" && Array.isArray(s.default)) {
      return s.default;
    }
    if (
      s.type === "object" &&
      typeof s.default === "object" &&
      s.default !== null &&
      !Array.isArray(s.default)
    ) {
      return s.default;
    }
    if (s.type !== "object" && s.type !== "array") {
      return s.default;
    }
  }
  const t = s.type;
  if (t === "object" && s.properties) {
    const o: Record<string, unknown> = {};
    for (const [k, sub] of entriesInSchemaOrder(
      s.properties,
      s["x-foxxycode-property-order"],
    )) {
      if (sub.default !== undefined) {
        o[k] = sub.default;
      } else {
        o[k] = defaultForSchema(sub);
      }
    }
    return o;
  }
  if (t === "array") {
    return [];
  }
  if (isStringMapSchema(s)) {
    return {};
  }
  if (t === "boolean") {
    return false;
  }
  if (t === "integer" || t === "number") {
    return 0;
  }
  if (s.enum && s.enum.length > 0) {
    return s.enum[0];
  }
  return "";
}

function SchemaField(props: {
  name: string;
  schema: JsonSchema;
  value: unknown;
  onChange: (v: unknown) => void;
  parentObj?: Record<string, unknown> | undefined;
  patchParent?: ((patch: Record<string, unknown>) => void) | undefined;
  path?: string | undefined;
  fieldOverride?: FieldOverride | undefined;
  focusPath?: string | undefined;
  /** Inherited from an ancestor section the running binary cannot support. */
  disabled?: boolean | undefined;
  i18nDomain?: string | undefined;
  /** Translate children, but let the enclosing array describe the row itself. */
  i18nInheritOnly?: boolean | undefined;
  entryLabel?: string | undefined;
}) {
  const {
    name,
    schema,
    value,
    onChange,
    parentObj,
    patchParent,
    fieldOverride,
    focusPath,
    entryLabel,
    i18nDomain,
    i18nInheritOnly,
  } = props;
  const path = props.path ?? name;
  // A section missing its build tag disables itself and everything under it.
  const missingTag = schema["x-foxxycode-build-tag-missing"] === true;
  const disabled = props.disabled === true || missingTag;
  const label = i18nInheritOnly
    ? schema.title || name
    : schemaFieldLabel(i18nDomain, path, schema.title, name);
  const desc = i18nInheritOnly
    ? schema.description
    : schemaFieldDesc(i18nDomain, path, schema.description);
  // Do not name this `t`: it would shadow the imported i18n t() used below.
  const fieldType = schema.type;
  const { t: tr, tp } = useT();
  // When this field is the requested focus target (e.g. `api_key` after an
  // import), focus and scroll it into view once on mount via a callback ref.
  const focusedOnce = useRef(false);
  // Reveal state for secret string fields (e.g. provider api_key); masked by default.
  const [reveal, setReveal] = useState(false);
  const focusRef = (el: HTMLInputElement | null) => {
    if (el && path === focusPath && !focusedOnce.current) {
      focusedOnce.current = true;
      el.focus();
      // scrollIntoView is unavailable in jsdom (tests) — guard the call.
      if (typeof el.scrollIntoView === "function") {
        el.scrollIntoView({ block: "center" });
      }
    }
  };

  // Every field stands in a box that carries its anchor. The frame of one list
  // entry has none: it is drawn with the list's path and would repeat its anchor.
  const box = (node: ReactNode) =>
    entryLabel === undefined ? (
      <div
        className="settings-field"
        data-settings-anchor={fieldAnchor(i18nDomain, path)}
      >
        {node}
      </div>
    ) : (
      node
    );

  if (fieldOverride) {
    const override = fieldOverride({
      path,
      schema,
      value,
      onChange,
      parentObj,
      patchParent,
    });
    // false: the override draws nothing for this field, and nothing is a box.
    if (override === false) {
      return null;
    }
    if (override != null) {
      return box(<>{override}</>);
    }
  }
  let ph = placeholderFromDefault(schema);
  if (
    schema["x-foxxycode-provider-api-key-env-placeholder"] === true &&
    parentObj
  ) {
    const pname =
      parentObj["name"] === undefined || parentObj["name"] === null
        ? ""
        : String(parentObj["name"]);
    ph = providerApiKeyFieldPlaceholder(pname);
  }

  if (fieldType === "object" && schema.properties) {
    const obj =
      value && typeof value === "object" && !Array.isArray(value)
        ? (value as Record<string, unknown>)
        : (defaultForSchema(schema) as Record<string, unknown>);
    const fields = entriesInSchemaOrder(
      schema.properties,
      schema["x-foxxycode-property-order"],
    ).map(([k, sub]) => (
      <SchemaField
        key={k}
        name={k}
        schema={sub}
        value={obj[k]}
        parentObj={obj}
        path={path ? `${path}.${k}` : k}
        fieldOverride={fieldOverride}
        i18nDomain={i18nDomain}
        focusPath={focusPath}
        disabled={disabled}
        patchParent={(patch) => onChange({ ...obj, ...patch })}
        onChange={(nv) => onChange({ ...obj, [k]: nv })}
      />
    ));
    if (entryLabel !== undefined) {
      return (
        <fieldset
          className="settings-fieldset settings-array-entry"
          aria-label={entryLabel}
        >
          <div className="settings-nested">{fields}</div>
        </fieldset>
      );
    }
    return box(
      <fieldset
        className={
          disabled
            ? "settings-fieldset settings-fieldset-disabled"
            : "settings-fieldset"
        }
        disabled={disabled || undefined}
      >
        <LegendWithHint label={label} description={desc} />
        {missingTag ? (
          <p
            className="settings-build-tag-notice"
            data-testid="settings-build-tag-notice"
          >
            {t("settings.buildTagMissing", {
              tag: schema["x-foxxycode-requires-build-tag"] ?? "",
            })}
          </p>
        ) : null}
        <div className="settings-nested">{fields}</div>
      </fieldset>,
    );
  }

  if (isStringMapSchema(schema)) {
    return box(
      <StringMapField
        label={label}
        description={desc}
        value={value}
        onChange={onChange}
      />,
    );
  }

  if (fieldType === "array" && schema.items) {
    const arr = Array.isArray(value) ? [...value] : [];
    const itemSchema = schema.items;
    const scalarItems = isScalarItem(itemSchema);
    const setCount = schema.writeOnly ? configuredCount(schema, parentObj) : 0;
    return box(
      <fieldset
        className={
          disabled
            ? "settings-fieldset settings-fieldset-disabled"
            : "settings-fieldset"
        }
        disabled={disabled || undefined}
      >
        <LegendWithHint label={label} description={desc} />
        {setCount > 0 ? (
          <p
            className="settings-field-desc"
            data-testid="settings-secret-list-state"
          >
            {tp("settings.secret.listSet", setCount)}
          </p>
        ) : null}
        <ul className="settings-array">
          {arr.map((row, i) => (
            <li key={i} className="settings-array-row">
              <div className="settings-array-row-field">
                {scalarItems ? (
                  <ArrayItemControl
                    schema={itemSchema}
                    secret={schema.writeOnly === true}
                    value={row}
                    ariaLabel={`${label} ${i + 1}`}
                    onChange={(nv) => {
                      const next = [...arr];
                      next[i] = nv;
                      onChange(next);
                    }}
                  />
                ) : (
                  <SchemaField
                    name={`${name}[${i}]`}
                    schema={itemSchema}
                    value={row}
                    path={path}
                    fieldOverride={fieldOverride}
                    i18nDomain={i18nDomain}
                    i18nInheritOnly
                    focusPath={focusPath}
                    disabled={disabled}
                    entryLabel={`${label} ${i + 1}`}
                    parentObj={
                      row !== null &&
                      row !== undefined &&
                      typeof row === "object" &&
                      !Array.isArray(row)
                        ? (row as Record<string, unknown>)
                        : undefined
                    }
                    onChange={(nv) => {
                      const next = [...arr];
                      next[i] = nv;
                      onChange(next);
                    }}
                  />
                )}
              </div>
              <button
                type="button"
                disabled={disabled}
                className="settings-btn settings-btn-icon settings-btn-danger settings-array-remove"
                aria-label={t("settings.remove")}
                title={t("settings.remove")}
                onClick={() => {
                  const next = arr.filter((_, j) => j !== i);
                  onChange(next);
                }}
              >
                <IconTrash />
              </button>
            </li>
          ))}
        </ul>
        <button
          type="button"
          disabled={disabled}
          className="settings-btn"
          onClick={() => {
            const seed = defaultForSchema(itemSchema);
            onChange([...arr, seed]);
          }}
        >
          {t("settings.add")}
        </button>
      </fieldset>,
    );
  }

  if (fieldType === "boolean") {
    // A key the configuration never set is not automatically off: the schema says
    // what its absence means (models[].stream defaults to true), and a switch drawn
    // from Boolean(undefined) would report the opposite of how the agent behaves.
    const checked =
      value === undefined || value === null
        ? Boolean(schema.default)
        : Boolean(value);
    return box(
      <SwitchField
        checked={checked}
        onChange={(next) => onChange(next)}
        label={label}
        description={desc || undefined}
        disabled={disabled}
      />,
    );
  }

  if (schema.enum && schema.enum.length > 0) {
    const fallback = defaultForSchema(schema);
    const v =
      value === undefined || value === null || value === ""
        ? fallback === undefined || fallback === null
          ? ""
          : String(fallback)
        : String(value);
    return box(
      <div className="settings-row">
        <FieldLabel label={label} description={desc} />
        <Combobox
          disabled={disabled}
          value={v}
          ariaLabel={label}
          showOptionLabel
          options={schema.enum.map((opt) => ({
            value: String(opt),
            label: tSchemaEnumLabel(String(opt), path),
          }))}
          onChange={(raw) => {
            const match = schema.enum!.find((x) => String(x) === raw);
            onChange(match !== undefined ? match : raw);
          }}
        />
      </div>,
    );
  }

  if (fieldType === "integer" || fieldType === "number") {
    const blankIsUnset = schema.default === null;
    let n: number | "";
    if (blankIsUnset && (value === undefined || value === null)) {
      n = "";
    } else if (typeof value === "number" && Number.isFinite(value)) {
      n = value;
    } else if (
      typeof schema.default === "number" &&
      Number.isFinite(schema.default)
    ) {
      n = schema.default;
    } else {
      const parsed = Number(value);
      n = Number.isFinite(parsed) ? parsed : 0;
    }
    return box(
      <div className="settings-row">
        <FieldLabel label={label} description={desc} />
        <input
          className="settings-input"
          type="number"
          disabled={disabled}
          value={n}
          min={schema.minimum}
          max={schema.maximum}
          placeholder={ph}
          aria-label={label}
          onChange={(e: ChangeEvent<HTMLInputElement>) => {
            const x = e.target.valueAsNumber;
            onChange(Number.isFinite(x) ? x : blankIsUnset ? undefined : 0);
          }}
        />
      </div>,
    );
  }

  const s =
    value === undefined || value === null
      ? schema.default !== undefined && schema.default !== null
        ? String(schema.default)
        : ""
      : String(value);
  if (schema.writeOnly) {
    // The document serves it empty; empty keeps what is set, a value replaces
    // it. The placeholder is what says which of the two an empty field means.
    const set = configuredCount(schema, parentObj) > 0;
    return box(
      <div className="settings-row">
        <FieldLabel label={label} description={desc} />
        <input
          className="settings-input"
          type="password"
          autoComplete="new-password"
          value={s}
          placeholder={
            set ? tr("settings.secret.keep") : tr("settings.secret.unset")
          }
          aria-label={label}
          data-testid={`settings-secret-${path}`}
          onChange={(e: ChangeEvent<HTMLInputElement>) =>
            onChange(e.target.value)
          }
        />
      </div>,
    );
  }
  if (schema["x-foxxycode-proxy-url"] === true) {
    return (
      <div className="settings-row">
        <span className="settings-label">{label}</span>
        {desc ? <p className="settings-field-desc">{desc}</p> : null}
        <ProxyUrlField
          inputRef={focusRef}
          value={s}
          onChange={onChange}
          ariaLabel={label}
          placeholder={ph}
          title={desc || undefined}
          disabled={disabled}
          inputClassName="settings-input"
          rowClassName="settings-key-row"
          buttonClassName="settings-key-toggle settings-proxy-edit"
        />
      </div>
    );
  }
  const secret = schema["x-foxxycode-secret"] === true;
  const input = (
    <input
      ref={focusRef}
      className="settings-input"
      type={secret ? (reveal ? "text" : "password") : "text"}
      disabled={disabled}
      value={s}
      placeholder={ph}
      pattern={schema.pattern}
      title={desc || undefined}
      aria-label={label}
      autoComplete={secret ? "off" : undefined}
      onChange={(e: ChangeEvent<HTMLInputElement>) => onChange(e.target.value)}
    />
  );
  return box(
    <div className="settings-row">
      <FieldLabel label={label} description={desc} />
      {secret ? (
        <div className="settings-key-row">
          {input}
          <button
            type="button"
            className="settings-key-toggle"
            onClick={() => setReveal((v) => !v)}
          >
            {reveal ? t("settings.hideKey") : t("settings.showKey")}
          </button>
        </div>
      ) : (
        input
      )}
    </div>,
  );
}

/** A list item that is one value (a path, a number, a choice), not an object. */
export function isScalarItem(sub: JsonSchema): boolean {
  return (
    sub.type === "string" || sub.type === "number" || sub.type === "integer"
  );
}

/**
 * ArrayItemControl is one entry of a list of plain values: the bare input
 * (or the choice of an enum), no label of its own - the list's legend names
 * them all, and "dirs[0]" over every row named nothing.
 */
function ArrayItemControl(props: {
  schema: JsonSchema;
  /** An entry of a write-only list (a relay's pairing tokens). */
  secret?: boolean;
  value: unknown;
  ariaLabel: string;
  onChange: (v: unknown) => void;
}) {
  const { schema, value, ariaLabel, onChange, secret } = props;
  const text = value === undefined || value === null ? "" : String(value);
  if (schema.enum && schema.enum.length > 0) {
    return (
      <Combobox
        value={text}
        ariaLabel={ariaLabel}
        options={schema.enum.map((opt) => ({ value: String(opt) }))}
        onChange={(raw) => {
          const match = schema.enum!.find((x) => String(x) === raw);
          onChange(match !== undefined ? match : raw);
        }}
      />
    );
  }
  if (schema.type === "number" || schema.type === "integer") {
    return (
      <input
        className="settings-input"
        type="number"
        value={text}
        aria-label={ariaLabel}
        onChange={(e) => {
          const n = e.target.valueAsNumber;
          onChange(Number.isFinite(n) ? n : 0);
        }}
      />
    );
  }
  return (
    <input
      className="settings-input"
      type={secret ? "password" : "text"}
      autoComplete={secret ? "new-password" : undefined}
      value={text}
      aria-label={ariaLabel}
      onChange={(e) => onChange(e.target.value)}
    />
  );
}

/** One row of a map being edited: the name as typed, its value, and a key of
 * its own, so a removed row takes its focus with it instead of handing the next
 * row's trash to a second key press. */
type MapRow = { id: number; name: string; value: string };

function mapRowsOf(value: unknown, nextId: () => number): MapRow[] {
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    return [];
  }
  return Object.entries(value as Record<string, unknown>).map(([name, v]) => ({
    id: nextId(),
    name,
    value: v === undefined || v === null ? "" : String(v),
  }));
}

/** The document the rows stand for: a row without a name is left out, and of
 * two rows with one name the later one wins, as a later key does in YAML.
 * Object.fromEntries defines own keys, so a name such as __proto__ is a key
 * like any other rather than the object's prototype. */
function mapOfRows(
  rows: ReadonlyArray<Pick<MapRow, "name" | "value">>,
): Record<string, string> {
  return Object.fromEntries(
    rows.flatMap((row): Array<[string, string]> => {
      const name = row.name.trim();
      return name === "" ? [] : [[name, row.value]];
    }),
  );
}

function sameMap(a: Record<string, string>, b: unknown): boolean {
  const other = mapOfRows(mapRowsOf(b, () => 0));
  const keys = Object.keys(a);
  const otherKeys = Object.keys(other);
  return (
    keys.length === otherKeys.length &&
    keys.every((k, i) => otherKeys[i] === k && other[k] === a[k])
  );
}

/**
 * StringMapField edits a map of plain values (isStringMapSchema) as rows of two
 * bare inputs, the name and then the value, each beside its trash, with Add
 * under the rows. The rows are the form's own: a row whose name is still empty
 * stays on screen and out of the document, and so does the earlier of two rows
 * with one name. A change that leaves the document as it was (Add, a value typed
 * into a row with no name yet) is no edit of the form. A document that stops
 * matching the rows came from outside the form - a reload, a save elsewhere -
 * and replaces them.
 */
function StringMapField(props: {
  label: string;
  description: string | undefined;
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const { label, description, value, onChange } = props;
  const tr = t;
  const lastId = useRef(0);
  const nextId = () => ++lastId.current;
  const [rows, setRows] = useState<MapRow[]>(() => mapRowsOf(value, nextId));
  const [shown, setShown] = useState<unknown>(value);
  if (value !== shown) {
    // Taken while rendering, like the settings copy itself: an effect would
    // draw one frame of the stale rows first.
    setShown(value);
    if (!sameMap(mapOfRows(rows), value)) {
      setRows(mapRowsOf(value, nextId));
    }
  }
  const update = (next: MapRow[]) => {
    setRows(next);
    const doc = mapOfRows(next);
    if (!sameMap(doc, value)) {
      onChange(doc);
    }
  };
  const edit = (id: number, patch: Partial<MapRow>) =>
    update(rows.map((row) => (row.id === id ? { ...row, ...patch } : row)));
  return (
    <fieldset className="settings-fieldset">
      <LegendWithHint label={label} description={description} />
      <ul className="settings-array settings-map">
        {rows.map((row, i) => (
          <li key={row.id} className="settings-array-row">
            <div className="settings-array-row-field settings-map-entry">
              <input
                className="settings-input settings-map-name"
                type="text"
                value={row.name}
                placeholder={tr("settings.map.namePlaceholder")}
                aria-label={tr("settings.map.nameAria", { label, n: i + 1 })}
                spellCheck={false}
                autoComplete="off"
                onChange={(e: ChangeEvent<HTMLInputElement>) =>
                  edit(row.id, { name: e.target.value })
                }
              />
              <input
                className="settings-input settings-map-value"
                type="text"
                value={row.value}
                placeholder={tr("settings.map.valuePlaceholder")}
                aria-label={tr("settings.map.valueAria", { label, n: i + 1 })}
                spellCheck={false}
                autoComplete="off"
                onChange={(e: ChangeEvent<HTMLInputElement>) =>
                  edit(row.id, { value: e.target.value })
                }
              />
            </div>
            <button
              type="button"
              className="settings-btn settings-btn-icon settings-btn-danger settings-array-remove"
              aria-label={tr("settings.remove")}
              title={tr("settings.remove")}
              onClick={() => update(rows.filter((r) => r.id !== row.id))}
            >
              <IconTrash />
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        className="settings-btn"
        onClick={() => update([...rows, { id: nextId(), name: "", value: "" }])}
      >
        {tr("settings.add")}
      </button>
    </fieldset>
  );
}

/** A field that renders as a fieldset of its own: a list, a map or a nested object. */
export function isBlockField(sub: JsonSchema): boolean {
  return (
    (sub.type === "object" && sub.properties !== undefined) ||
    (sub.type === "array" && sub.items !== undefined) ||
    isStringMapSchema(sub)
  );
}

/**
 * A block of a SchemaForm: a fieldset with a legend over some of the form's
 * top-level fields. A group with `paths` takes exactly those keys; the first
 * group without `paths` takes every key no other group names, except that a
 * list or a nested object stands as a block of its own beside it. A root
 * `enable` switch no group names opens the form, outside every group. A
 * `collapsible` group starts folded and opens from the chevron in its legend.
 * A `description` goes behind the (i) beside the legend, like a field's.
 * Each group stands where its first field stands in the schema's order.
 */
export type SchemaFormGroup = {
  id: string;
  legend: string;
  description?: string | undefined;
  paths?: string[] | undefined;
  collapsible?: boolean | undefined;
};

/**
 * CollapsibleFieldset is a settings fieldset that folds: the legend is a
 * button, the app's chevron (right while folded, down while open) hanging in
 * front of the name the way a transcript row's does, so the name starts where
 * every other legend's does. Folded, there is no frame at all, only that
 * line; opened, it is an ordinary fieldset. The body stays mounted, hidden,
 * so a field keeps what it remembers (the proxy switch its URL) across a
 * fold.
 */
export function CollapsibleFieldset(props: {
  legend: string;
  children: ReactNode;
  testid?: string | undefined;
  defaultOpen?: boolean | undefined;
  anchor?: string | undefined;
}) {
  const [open, setOpen] = useState(props.defaultOpen === true);
  const bodyId = useId();
  const fieldsetRef = useRef<HTMLFieldSetElement>(null);
  // A search revealing something inside opens this fold. A layout effect: the
  // reveal asks as soon as the box is in the page, before a passive effect runs.
  useLayoutEffect(() => {
    const fieldset = fieldsetRef.current;
    if (!fieldset) {
      return;
    }
    const reveal = () => setOpen(true);
    fieldset.addEventListener(SETTINGS_REVEAL_EVENT, reveal);
    return () => fieldset.removeEventListener(SETTINGS_REVEAL_EVENT, reveal);
  }, []);
  return (
    <fieldset
      ref={fieldsetRef}
      className={`settings-fieldset settings-fieldset--collapsible${open ? " is-open" : ""}`}
      data-testid={props.testid}
      data-settings-anchor={props.anchor}
    >
      <legend>
        <button
          type="button"
          className="settings-fieldset-toggle"
          aria-expanded={open}
          aria-controls={bodyId}
          data-testid={props.testid ? `${props.testid}-toggle` : undefined}
          onClick={() => setOpen((o) => !o)}
        >
          <Chevron open={open} />
          <span>{props.legend}</span>
        </button>
      </legend>
      <div id={bodyId} className="settings-form-group-body" hidden={!open}>
        {props.children}
      </div>
    </fieldset>
  );
}

export type FormLayoutNode =
  | { kind: "field"; key: string; schema: JsonSchema }
  | { kind: "group"; group: SchemaFormGroup; fields: [string, JsonSchema][] };

/**
 * What a SchemaForm draws at its top level and in which order: the section's
 * `enable` switch, then the fields and groups. The form renders from it and so
 * does the settings search index, so they cannot disagree about where a field
 * stands.
 */
export function layoutSchemaForm(
  schema: JsonSchema,
  groups: SchemaFormGroup[] | undefined,
): FormLayoutNode[] {
  if (schema.type !== "object" || !schema.properties) {
    return [];
  }
  const entries = entriesInSchemaOrder(
    schema.properties,
    schema["x-foxxycode-property-order"],
  );
  const all = groups ?? [];
  const named = new Set(all.flatMap((g) => g.paths ?? []));
  // Only the first group without paths takes the fields no group names.
  const catchAll = all.find((g) => !g.paths);
  // A section's own on/off switch opens the form, on no frame: it governs
  // everything below it rather than belonging to one block.
  const enableEntry = entries.find(
    ([k, sub]) => k === "enable" && sub.type === "boolean" && !named.has(k),
  );
  const rest = entries.filter((e) => e !== enableEntry);
  const nodes: FormLayoutNode[] = [];
  if (enableEntry) {
    nodes.push({ kind: "field", key: enableEntry[0], schema: enableEntry[1] });
  }
  if (all.length === 0) {
    for (const [key, sub] of rest) {
      nodes.push({ kind: "field", key, schema: sub });
    }
    return nodes;
  }
  // The group a field is laid out in: the one naming it, else the catch-all,
  // except that a list or nested object is a block of its own.
  const groupOf = (k: string, sub: JsonSchema): SchemaFormGroup | undefined =>
    all.find((g) => g.paths?.includes(k)) ??
    (catchAll && !isBlockField(sub) ? catchAll : undefined);
  // Every group stands where its first field does, and a field no group takes
  // stands in place, so nothing leaves the form.
  const placed = new Set<string>();
  for (const [k, sub] of rest) {
    const g = groupOf(k, sub);
    if (!g) {
      nodes.push({ kind: "field", key: k, schema: sub });
      continue;
    }
    if (placed.has(g.id)) {
      continue;
    }
    placed.add(g.id);
    nodes.push({
      kind: "group",
      group: g,
      fields: rest.filter(([k2, sub2]) => groupOf(k2, sub2) === g),
    });
  }
  return nodes;
}

/** The anchor of a field's box: its settings domain and its path in the form. */
export function fieldAnchor(domain: string | undefined, path: string): string {
  return `${domain ?? ""}:${path}`;
}

export function groupAnchor(domain: string | undefined, id: string): string {
  return `group:${domain ?? ""}:${id}`;
}

export function SchemaForm(props: {
  schema: JsonSchema;
  value: Record<string, unknown>;
  onChange: (next: Record<string, unknown>) => void;
  fieldOverride?: FieldOverride | undefined;
  /** Dotted field path to focus + scroll into view once on mount (e.g. `api_key`). */
  focusPath?: string | undefined;
  /** Lay out top-level fields in named groups. */
  groups?: SchemaFormGroup[] | undefined;
  i18nDomain?: string | undefined;
}) {
  const { schema, value, onChange, fieldOverride, focusPath, i18nDomain } =
    props;
  if (schema.type !== "object" || !schema.properties) {
    return <p className="settings-muted">{t("settings.unsupportedSchema")}</p>;
  }
  // Whole sections carry the build-tag marker as well as nested fields.
  const missingTag = schema["x-foxxycode-build-tag-missing"] === true;
  const renderEntry = ([k, sub]: [string, JsonSchema]) => (
    <SchemaField
      key={k}
      name={k}
      schema={sub}
      value={value[k]}
      parentObj={value}
      path={k}
      fieldOverride={fieldOverride}
      i18nDomain={i18nDomain}
      focusPath={focusPath}
      disabled={missingTag}
      patchParent={(patch) => onChange({ ...value, ...patch })}
      onChange={(nv) => onChange({ ...value, [k]: nv })}
    />
  );
  const renderGroup = (g: SchemaFormGroup, fields: [string, JsonSchema][]) => {
    const testid = `settings-group-${g.id}`;
    return g.collapsible ? (
      <CollapsibleFieldset
        key={`group:${g.id}`}
        legend={g.legend}
        testid={testid}
        anchor={groupAnchor(i18nDomain, g.id)}
      >
        {fields.map(renderEntry)}
      </CollapsibleFieldset>
    ) : (
      <fieldset
        key={`group:${g.id}`}
        className="settings-fieldset settings-form-group"
        data-testid={testid}
        data-settings-anchor={groupAnchor(i18nDomain, g.id)}
      >
        <LegendWithHint label={g.legend} description={g.description} />
        <div className="settings-form-group-body">
          {fields.map(renderEntry)}
        </div>
      </fieldset>
    );
  };
  return (
    <div
      className={
        missingTag
          ? "settings-schema-root settings-fieldset-disabled"
          : "settings-schema-root"
      }
    >
      {missingTag ? (
        <p
          className="settings-build-tag-notice"
          data-testid="settings-build-tag-notice"
        >
          {t("settings.buildTagMissing", {
            tag: schema["x-foxxycode-requires-build-tag"] ?? "",
          })}
        </p>
      ) : null}
      {layoutSchemaForm(schema, props.groups).map((node) =>
        node.kind === "field"
          ? renderEntry([node.key, node.schema])
          : renderGroup(node.group, node.fields),
      )}
    </div>
  );
}
