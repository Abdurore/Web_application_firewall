import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { contrastRatio } from "../src/lib/contrast";
import { colors, graphicPairs, textPairs } from "../src/lib/theme";

describe("contrast helper", () => {
  it("matches known WCAG values", () => {
    expect(contrastRatio("#000000", "#ffffff")).toBeCloseTo(21, 1);
    expect(contrastRatio("#777777", "#ffffff")).toBeCloseTo(4.48, 2);
  });
});

describe("theme meets WCAG 2.2 AA", () => {
  it.each(textPairs)("%s >= 4.5:1", (_, fg, bg) => {
    expect(contrastRatio(colors[fg], colors[bg])).toBeGreaterThanOrEqual(4.5);
  });
  it.each(graphicPairs)("%s >= 3:1", (_, fg, bg) => {
    expect(contrastRatio(colors[fg], colors[bg])).toBeGreaterThanOrEqual(3);
  });
  it("styles.css uses the same colours as theme.ts", () => {
    const css = readFileSync(resolve(process.cwd(), "src/styles.css"), "utf8").toLowerCase();
    for (const hex of [colors.bg, colors.panel, colors.text, colors.muted, colors.blocked, colors.allowed, colors.wouldBlock]) {
      expect(css).toContain(hex);
    }
  });
});
