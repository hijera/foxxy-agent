import assert from "node:assert/strict";
import test from "node:test";
import { transformCoddyColorMix } from "../../main/resources/coddy-ui-compat/color_mix.js";

test("keeps a stylesheet without color-mix unchanged", () => {
  const css = ":root{--text:#fff}.card{color:var(--text)}";
  assert.equal(transformCoddyColorMix(css), css);
});

test("inlines a literal mix that is identical across themes", () => {
  const css = ".card{color:color-mix(in srgb,#000000 50%,#ffffff)}";
  assert.equal(transformCoddyColorMix(css), ".card{color:#808080}");
});

test("emits per-theme values for variable colors", () => {
  const css = `:root,[data-theme=dark]{--text:#ffffff;--blend:transparent}[data-theme=light]{--text:#18181b;--blend:#ffffff}.card{color:color-mix(in srgb,var(--text) 50%,var(--blend))}`;
  const out = transformCoddyColorMix(css);
  assert.doesNotMatch(out, /color-mix\(/);
  const variable = out.match(/var\((--foxxycode-cmix-[a-z0-9]+)\)/)?.[1];
  assert.ok(variable);
  assert.match(out, new RegExp(`\\[data-theme="dark"\\]\\{${variable}:rgba\\(255, 255, 255, 0\\.5\\)\\}`));
  assert.match(out, new RegExp(`\\[data-theme="light"\\]\\{${variable}:#8c8c8d\\}`));
});

test("normalizes alpha when percentages sum below one hundred", () => {
  const css = ".card{color:color-mix(in srgb,#ffffff 30%,#000000 30%)}";
  assert.equal(transformCoddyColorMix(css), ".card{color:rgba(128, 128, 128, 0.6)}");
});

test("resolves a variable whose value is another mix", () => {
  const css = `:root,[data-theme=dark]{--text:#fff;--mixed:color-mix(in srgb,var(--text) 50%,transparent)}.card{color:var(--mixed)}`;
  const out = transformCoddyColorMix(css);
  assert.match(out, /rgba\(255, 255, 255, 0\.5\)/);
  assert.doesNotMatch(out, /color-mix\(/);
});

test("leaves an unknown future syntax in place", () => {
  const css = ".card{color:color-mix(in oklch,red,blue)}";
  assert.equal(transformCoddyColorMix(css), css);
});
