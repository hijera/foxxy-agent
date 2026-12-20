(function installFoxxyCodeIntellijPolyfills() {
  const root = typeof globalThis === "object" ? globalThis : window;
  const crypto = root.crypto || root.msCrypto;
  if (crypto && typeof crypto.randomUUID !== "function" && crypto.getRandomValues) {
    crypto.randomUUID = function randomUUID() {
      const bytes = crypto.getRandomValues(new Uint8Array(16));
      bytes[6] = (bytes[6] & 0x0f) | 0x40;
      bytes[8] = (bytes[8] & 0x3f) | 0x80;
      const hex = [];
      for (let i = 0; i < 16; i++) hex.push((bytes[i] + 0x100).toString(16).slice(1));
      return hex[0]+hex[1]+hex[2]+hex[3]+"-"+hex[4]+hex[5]+"-"+hex[6]+hex[7]+"-"+hex[8]+hex[9]+"-"+hex[10]+hex[11]+hex[12]+hex[13]+hex[14]+hex[15];
    };
  }

  function groupBy(items, callback) {
    const groups = Object.create(null);
    let index = 0;
    for (const item of items) {
      const key = String(callback(item, index++));
      if (!groups[key]) groups[key] = [];
      groups[key].push(item);
    }
    return groups;
  }
  if (typeof Object.groupBy !== "function") Object.groupBy = groupBy;
  if (typeof Map.groupBy !== "function") {
    Map.groupBy = function mapGroupBy(items, callback) {
      const groups = new Map();
      let index = 0;
      for (const item of items) {
        const key = callback(item, index++);
        const group = groups.get(key);
        if (group) group.push(item);
        else groups.set(key, [item]);
      }
      return groups;
    };
  }
})();

let legacyStylesStarted = false;

export function activate() {
  if (typeof document === "undefined") return;
  if (new URLSearchParams(document.location.search).get("embed") === "intellij") {
    document.documentElement.dataset.foxxycodeIntellij = "true";
    installCoddyWorkspaceRestrictions();
  }
  if (legacyStylesStarted || document.documentElement.dataset.coddyEngine !== "legacy") return;
  const link = document.querySelector('link[rel="stylesheet"][href$="/styles.css"]');
  if (!link) return;
  legacyStylesStarted = true;
  fetch(link.href).then((response) => response.ok ? response.text() : Promise.reject(new Error("stylesheet unavailable"))).then((css) => {
    const style = document.createElement("style");
    style.dataset.foxxycodeColorMix = "resolved";
    style.textContent = transformCoddyColorMix(css);
    link.parentNode.insertBefore(style, link.nextSibling);
  }).catch(() => {
    legacyStylesStarted = false;
  });
}

const NAMED_COLORS = {
  transparent: { r: 0, g: 0, b: 0, a: 0 },
  white: { r: 255, g: 255, b: 255, a: 1 },
  black: { r: 0, g: 0, b: 0, a: 1 },
};

function splitTopLevel(input, separator) {
  const parts = [];
  let depth = 0;
  let current = "";
  for (const ch of input) {
    if (ch === "(") depth++;
    else if (ch === ")") depth--;
    if (depth === 0 && ch === separator) {
      parts.push(current);
      current = "";
    } else current += ch;
  }
  parts.push(current);
  return parts.map((part) => part.trim()).filter(Boolean);
}

function splitWhitespace(input) {
  const parts = [];
  let depth = 0;
  let current = "";
  for (const ch of input) {
    if (ch === "(") depth++;
    else if (ch === ")") depth--;
    if (depth === 0 && /\s/.test(ch)) {
      if (current) parts.push(current);
      current = "";
    } else current += ch;
  }
  if (current) parts.push(current);
  return parts;
}

function parseHex(token) {
  const hex = token.slice(1);
  const expand = (value) => parseInt(value.length === 1 ? value + value : value, 16);
  if (hex.length === 3 || hex.length === 4) {
    return {
      r: expand(hex[0]), g: expand(hex[1]), b: expand(hex[2]),
      a: hex.length === 4 ? expand(hex[3]) / 255 : 1,
    };
  }
  if (hex.length === 6 || hex.length === 8) {
    return {
      r: expand(hex.slice(0, 2)), g: expand(hex.slice(2, 4)), b: expand(hex.slice(4, 6)),
      a: hex.length === 8 ? expand(hex.slice(6, 8)) / 255 : 1,
    };
  }
  return null;
}

function parseRgb(token) {
  const match = token.match(/^rgba?\((.*)\)$/is);
  if (!match) return null;
  const inner = match[1].trim();
  let values;
  if (inner.includes(",")) values = inner.split(",").map((value) => value.trim());
  else {
    const [rgb, alpha] = inner.split("/").map((value) => value.trim());
    values = rgb.split(/\s+/);
    if (alpha !== undefined) values.push(alpha);
  }
  if (values.length !== 3 && values.length !== 4) return null;
  const channel = (value) => value.endsWith("%") ? parseFloat(value) * 2.55 : parseFloat(value);
  const alpha = (value) => value.endsWith("%") ? parseFloat(value) / 100 : parseFloat(value);
  const color = {
    r: channel(values[0]), g: channel(values[1]), b: channel(values[2]),
    a: values.length === 4 ? alpha(values[3]) : 1,
  };
  return Object.values(color).some((value) => Number.isNaN(value)) ? null : color;
}

function formatColor(color) {
  const r = Math.round(color.r);
  const g = Math.round(color.g);
  const b = Math.round(color.b);
  if (color.a >= 0.9995) {
    const hex = (value) => value.toString(16).padStart(2, "0");
    return `#${hex(r)}${hex(g)}${hex(b)}`;
  }
  if (color.a <= 0.0005) return "rgba(0, 0, 0, 0)";
  return `rgba(${r}, ${g}, ${b}, ${parseFloat(color.a.toFixed(4))})`;
}

function normalize(expression) {
  return expression.replace(/\s+/g, " ").replace(/\s*([(),])\s*/g, "$1").trim();
}

function hash(expression) {
  let value = 0x811c9dc5;
  for (let i = 0; i < expression.length; i++) {
    value ^= expression.charCodeAt(i);
    value = Math.imul(value, 0x01000193);
  }
  return (value >>> 0).toString(36);
}

function expressions(value) {
  const result = [];
  const lower = value.toLowerCase();
  let from = 0;
  for (;;) {
    const start = lower.indexOf("color-mix(", from);
    if (start < 0) break;
    let depth = 0;
    let end = -1;
    for (let i = start + 9; i < value.length; i++) {
      if (value[i] === "(") depth++;
      else if (value[i] === ")") {
        depth--;
        if (depth === 0) {
          end = i;
          break;
        }
      }
    }
    if (end < 0) return [];
    result.push(value.slice(start, end + 1));
    from = end + 1;
  }
  return result;
}

function themeVariables(css) {
  const base = new Map();
  const byTheme = new Map();
  const ids = [];
  const rule = /((?:\s|:root|\[data-theme=(?:"[a-z-]+"|[a-z-]+)\]|,)+)\{([^{}]*)\}/g;
  for (let match; (match = rule.exec(css)) !== null;) {
    const selectors = match[1].split(",").map((selector) => selector.trim());
    const matched = [];
    for (const selector of selectors) {
      if (selector === ":root") matched.push("");
      else {
        const theme = selector.match(/^\[data-theme=(?:"([a-z-]+)"|([a-z-]+))\]$/);
        if (!theme) {
          matched.length = 0;
          break;
        }
        matched.push(theme[1] || theme[2]);
      }
    }
    if (matched.length === 0) continue;
    const declaration = /(?:^|;)\s*(--[\w-]+)\s*:\s*([^;]+)/g;
    for (let item; (item = declaration.exec(match[2])) !== null;) {
      for (const id of matched) {
        if (!id) base.set(item[1], item[2].trim());
        else {
          if (!byTheme.has(id)) byTheme.set(id, new Map());
          byTheme.get(id).set(item[1], item[2].trim());
        }
      }
    }
    for (const id of matched) if (id && !ids.includes(id)) ids.push(id);
  }
  return { base, byTheme, ids: ids.length ? ids : ["__base__"] };
}

function evaluate(expression, theme, themes, stack = []) {
  const args = splitTopLevel(expression.slice(10, -1), ",");
  if (args.length !== 3 || !/^in\s+srgb$/i.test(args[0])) throw new Error("unsupported color-mix");

  const resolve = (raw) => {
    const token = raw.trim();
    const named = NAMED_COLORS[token.toLowerCase()];
    if (named) return { ...named };
    if (token.startsWith("#")) {
      const color = parseHex(token);
      if (color) return color;
      throw new Error("invalid hex");
    }
    if (/^rgba?\(/i.test(token)) {
      const color = parseRgb(token);
      if (color) return color;
      throw new Error("invalid rgb");
    }
    const variable = token.match(/^var\(\s*(--[\w-]+)\s*(?:,([\s\S]*))?\)$/);
    if (!variable) throw new Error("unsupported color");
    if (stack.includes(variable[1]) || stack.length > 10) throw new Error("variable cycle");
    let value = themes.byTheme.get(theme)?.get(variable[1]);
    if (value === undefined) value = themes.base.get(variable[1]);
    if (value === undefined && variable[2] !== undefined) value = variable[2].trim();
    if (value === undefined) throw new Error("unknown variable");
    const nested = expressions(value);
    if (nested.length === 1 && nested[0] === value.trim()) {
      return evaluate(nested[0], theme, themes, [...stack, variable[1]]);
    }
    return resolve(value);
  };

  const component = (raw) => {
    let percentage;
    const colors = [];
    for (const token of splitWhitespace(raw)) {
      const match = token.match(/^([\d.]+)%$/);
      if (match) {
        if (percentage !== undefined) throw new Error("duplicate percentage");
        percentage = parseFloat(match[1]);
      } else colors.push(token);
    }
    if (!colors.length) throw new Error("missing color");
    return { color: resolve(colors.join(" ")), percentage };
  };

  const first = component(args[1]);
  const second = component(args[2]);
  let p1 = first.percentage;
  let p2 = second.percentage;
  if (p1 === undefined && p2 === undefined) { p1 = 50; p2 = 50; }
  else if (p1 === undefined) p1 = 100 - p2;
  else if (p2 === undefined) p2 = 100 - p1;
  const sum = p1 + p2;
  if (sum <= 0) throw new Error("zero percentage");
  let multiplier = 1;
  if (sum !== 100) {
    if (sum < 100) multiplier = sum / 100;
    p1 /= sum;
    p2 /= sum;
  } else {
    p1 /= 100;
    p2 /= 100;
  }
  const a1 = first.color.a;
  const a2 = second.color.a;
  const alpha = a1 * p1 + a2 * p2;
  const mixed = { r: 0, g: 0, b: 0, a: alpha * multiplier };
  if (alpha > 0) {
    mixed.r = (first.color.r * a1 * p1 + second.color.r * a2 * p2) / alpha;
    mixed.g = (first.color.g * a1 * p1 + second.color.g * a2 * p2) / alpha;
    mixed.b = (first.color.b * a1 * p1 + second.color.b * a2 * p2) / alpha;
  }
  return formatColor(mixed);
}

export function transformCoddyColorMix(css) {
  const themes = themeVariables(css);
  const emitted = new Map();
  let transformed = css;
  for (const expression of new Set(expressions(css))) {
    try {
      const values = themes.ids.map((id) => evaluate(expression, id, themes));
      const normalized = normalize(expression);
      let key = hash(normalized);
      while (emitted.has(key) && emitted.get(key).expression !== normalized) key = hash(`${normalized}#${key}`);
      const same = values.every((value) => value === values[0]);
      const replacement = same ? values[0] : `var(--foxxycode-cmix-${key})`;
      transformed = transformed.split(expression).join(replacement);
      if (!same) emitted.set(key, { expression: normalized, values });
    } catch {
      // A syntax Coddy adds later stays as written; already resolved rules still apply.
    }
  }
  let extra = "";
  for (const [key, entry] of emitted) {
    for (let i = 0; i < themes.ids.length; i++) {
      const id = themes.ids[i];
      const selector = id === "__base__" ? ":root" : `[data-theme="${id}"]`;
      extra += `\n${selector}{--foxxycode-cmix-${key}:${entry.values[i]}}`;
    }
  }
  return transformed + extra;
}

function workspaceIdentity(element) {
  return element?.getAttribute("data-path") || element?.getAttribute("data-workspace") ||
    element?.getAttribute("title") || "";
}

function canonicalWorkspace(value) {
  let normalized = String(value || "").trim().replace(/\\/g, "/").replace(/\/+$/, "");
  if (/^[A-Za-z]:\//.test(normalized)) normalized = normalized.toLowerCase();
  return normalized;
}

export function restrictCoddyWorkspaceProjects(root = document) {
  const chip = root.querySelector('[data-testid="composer-workspace-chip"]');
  if (!chip) return;
  chip.setAttribute("aria-disabled", "true");
  chip.setAttribute("tabindex", "-1");
  if ("disabled" in chip) chip.disabled = true;
  const chipData = chip.dataset || {};
  if (!chipData.foxxycodeWorkspaceBound) {
    chipData.foxxycodeWorkspaceBound = "true";
    chip.addEventListener("click", (event) => { event.preventDefault(); event.stopImmediatePropagation(); }, true);
    chip.addEventListener("keydown", (event) => {
      if (event.key === "Enter" || event.key === " ") { event.preventDefault(); event.stopImmediatePropagation(); }
    }, true);
  }
  const current = canonicalWorkspace(workspaceIdentity(chip));
  root.querySelectorAll('[data-testid^="workspace-recent-row-"]').forEach((row) => {
    const candidate = canonicalWorkspace(workspaceIdentity(row));
    if (!current || candidate !== current) row.remove();
  });
  root.querySelector('[data-testid="workspace-open-folder"]')?.remove();
  root.querySelector(".workspace-modal")?.remove();
}

let workspaceObserver = null;
let workspaceApplyQueued = false;

function installCoddyWorkspaceRestrictions() {
  if (workspaceObserver) return;
  const apply = () => {
    if (workspaceApplyQueued) return;
    workspaceApplyQueued = true;
    queueMicrotask(() => {
      workspaceApplyQueued = false;
      restrictCoddyWorkspaceProjects(document);
    });
  };
  apply();
  workspaceObserver = new MutationObserver(apply);
  workspaceObserver.observe(document.body, { childList: true, subtree: true });
}
