// Turns stats into numbers for the KPI tiles and plain-English sentences for the chart
// text alternatives. Kept separate from the components so the maths is easy to test.
import type { Stats } from "../api/types";
import { categoryLabel, fmtNum, fmtPercent, fmtShort } from "./format";

export function totals(s: Stats) {
  const t = s.totals_by_action;
  const allowed = t.allowed ?? 0;
  const blocked = (t.blocked ?? 0) + (t.blocked_oversize ?? 0);
  const wouldBlock = t.would_block ?? 0;
  const total = allowed + blocked + wouldBlock;
  return { total, allowed, blocked, wouldBlock, blockRate: fmtPercent(blocked, total) };
}

export function seriesSummary(s: Stats): string {
  const { total, blocked, wouldBlock } = totals(s);
  if (total === 0) return "No requests in this window.";
  let peak = s.series[0];
  for (const b of s.series) {
    if (b.blocked + b.would_block > peak.blocked + peak.would_block) peak = b;
  }
  let text = `${fmtNum(total)} requests, ${fmtNum(blocked)} blocked (${fmtPercent(blocked, total)})`;
  if (wouldBlock > 0) text += `, ${fmtNum(wouldBlock)} would have been blocked in detect mode`;
  if (peak && peak.blocked + peak.would_block > 0) {
    text += `. Most attacks in the bucket starting ${fmtShort(peak.start)} (${fmtNum(peak.blocked + peak.would_block)})`;
  }
  return text + ".";
}

export function categoryRows(s: Stats) {
  return Object.entries(s.by_category)
    .map(([category, count]) => ({ category, label: categoryLabel(category), count }))
    .sort((a, b) => b.count - a.count);
}

export function categorySummary(s: Stats): string {
  const rows = categoryRows(s);
  if (rows.length === 0) return "No attacks detected in this window.";
  const all = rows.reduce((n, r) => n + r.count, 0);
  const parts = rows.map((r) => `${r.label} ${fmtNum(r.count)}`).join(", ");
  return `${fmtNum(all)} rule matches by category: ${parts}.`;
}

export function ipSummary(s: Stats): string {
  if (s.top_ips.length === 0) return "No traffic in this window.";
  const top = s.top_ips[0];
  return `${s.top_ips.length} busiest client ${s.top_ips.length === 1 ? "address" : "addresses"}. Top: ${top.ip} with ${fmtNum(top.total)} requests, ${fmtNum(top.blocked)} blocked.`;
}
