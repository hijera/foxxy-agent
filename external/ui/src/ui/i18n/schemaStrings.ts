import { getLocale } from "./i18n";
import { schemaEnumLabelRu, schemaTextRu } from "./messages/schema.ru";

/**
 * English labels for enum tokens that read better than the raw value. Keyed by
 * `<dotted field path>.<token>`, never by the token alone: a token is generic
 * (`keep`, `latest`) and the same spelling in another section must not inherit a
 * label about screenshots. The Russian overlay stays token-keyed, which is how the
 * schema-ru map has always worked.
 */
const schemaEnumLabelEn: Record<string, string> = {
  "browser.screenshot_settings.mode.keep": "Keep screenshots in context",
  "browser.screenshot_settings.mode.latest": "Remove intermediate screenshots",
  "browser.screenshot_settings.mode.replace_old":
    "Replace old screenshots with descriptions",
  "browser.screenshot_settings.mode.separate_session":
    "Process screenshots in a separate session",
};

/**
 * Translate a config JSON Schema string (a field `title` or `description` from
 * the Go backend). English is canonical; for `ru` we look up an overlay entry and
 * fall back to the original English text when none exists. Returns "" for
 * undefined/empty so callers can render nothing.
 */
export function tSchemaText(text: string | undefined | null): string {
  if (text === undefined || text === null || text === "") {
    return "";
  }
  if (getLocale() === "ru") {
    return schemaTextRu[text] ?? text;
  }
  return text;
}

/**
 * Human-readable label for an enum token. The token stays the config value; this
 * only affects how the option is shown in a dropdown. `fieldPath` is the dotted
 * path of the field in the settings document, which scopes a label to its own
 * enum. Falls back to the token.
 */
export function tSchemaEnumLabel(token: string, fieldPath?: string): string {
  const scoped = fieldPath
    ? schemaEnumLabelEn[`${fieldPath}.${token}`]
    : undefined;
  if (getLocale() === "ru") {
    return schemaEnumLabelRu[token] ?? scoped ?? token;
  }
  return scoped ?? token;
}
