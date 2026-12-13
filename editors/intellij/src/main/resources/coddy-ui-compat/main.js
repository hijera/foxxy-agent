import { transformCoddyColorMix } from "./color_mix.js";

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
  if (legacyStylesStarted || typeof document === "undefined") return;
  if (document.documentElement.dataset.coddyEngine !== "legacy") return;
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
