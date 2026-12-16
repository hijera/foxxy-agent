import { hasTranslation, translate } from "../i18n/i18n";
import { tSchemaText } from "../i18n/schemaStrings";

/**
 * Schema-driven settings fields carry their label and description inside the
 * server-provided JSON Schema (`title` / `description`). This module localizes
 * them on the client with keys derived as
 * `settings.schema.<domain>.<path>.label` / `.desc`.
 */

function fieldKey(
  domain: string,
  path: string,
  kind: "label" | "desc" | "ph",
): string {
  const where = path ? `${domain}.${path}` : domain;
  return `settings.schema.${where}.${kind}`;
}

/** Localized field label, falling back to the schema title and field name. */
export function schemaFieldLabel(
  domain: string | undefined,
  path: string,
  fallbackTitle: string | undefined,
  name: string,
): string {
  if (domain) {
    const key = fieldKey(domain, path, "label");
    if (hasTranslation(key)) {
      return translate(key);
    }
  }
  return fallbackTitle ? tSchemaText(fallbackTitle) : name;
}

/** Localized field description, falling back to the schema description. */
export function schemaFieldDesc(
  domain: string | undefined,
  path: string,
  fallbackDesc: string | undefined,
): string | undefined {
  if (domain) {
    const key = fieldKey(domain, path, "desc");
    if (hasTranslation(key)) {
      return translate(key);
    }
  }
  return fallbackDesc === undefined ? undefined : tSchemaText(fallbackDesc);
}

/** Localized input placeholder, when the dictionary defines one. */
export function schemaFieldPlaceholder(
  domain: string | undefined,
  path: string,
): string | undefined {
  if (domain) {
    const key = fieldKey(domain, path, "ph");
    if (hasTranslation(key)) {
      return translate(key);
    }
  }
  return undefined;
}
