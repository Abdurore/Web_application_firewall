// Runs axe-core (automated WCAG checks) on a container. jsdom cannot compute colours, so
// colour-contrast is disabled here; test/theme.test.ts and the Playwright run on real
// pages cover contrast instead.
import axe from "axe-core";

export async function axeViolations(el: Element) {
  const res = await axe.run(el, {
    runOnly: { type: "tag", values: ["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa", "best-practice"] },
    rules: { "color-contrast": { enabled: false }, region: { enabled: false } },
  });
  return res.violations.map((v) => `${v.id}: ${v.help} (${v.nodes.length}x) ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`);
}
