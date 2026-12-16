// Overview: KPI tiles and three charts for the chosen time window (1h / 24h / 7d).
// Data flow: /api/stats -> useStats (React Query, refreshed every 15 s) -> Recharts.
import { useSearchParams } from "react-router";
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Legend,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import { useHealth, useStats } from "../api/queries";
import { WINDOWS, type Health, type Stats, type Window } from "../api/types";
import { ChartCard } from "../components/ChartCard";
import { KpiTile } from "../components/KpiTile";
import { PageTitle } from "../components/Layout";
import { ErrorState, Loading } from "../components/StateViews";
import { fmtHM, fmtNum, fmtShort } from "../lib/format";
import { categoryRows, categorySummary, ipSummary, seriesSummary, totals } from "../lib/summaries";
import { colors } from "../lib/theme";
import { useReducedMotion } from "../lib/useReducedMotion";

const WINDOW_LABEL: Record<Window, string> = { "1h": "Last hour", "24h": "Last 24 hours", "7d": "Last 7 days" };

const axis = { stroke: colors.border, tick: { fill: colors.muted, fontSize: 12 } };
const tooltipStyle = {
  contentStyle: { background: colors.panel2, border: `1px solid ${colors.border}`, color: colors.text },
  labelStyle: { color: colors.text },
};

export function Overview() {
  const [params, setParams] = useSearchParams();
  const w = params.get("window");
  const window: Window = WINDOWS.includes(w as Window) ? (w as Window) : "1h";
  const stats = useStats(window);
  const health = useHealth();
  const reduced = useReducedMotion();

  const setWindow = (v: Window) => setParams(v === "1h" ? {} : { window: v }, { replace: true });

  return (
    <>
      <PageTitle sub="What the WAF has seen and stopped.">Overview</PageTitle>

      <fieldset className="mb-6">
        <legend className="mb-2 text-sm text-muted">Time window</legend>
        <div className="inline-flex rounded-md border border-line bg-panel p-0.5">
          {WINDOWS.map((v) => (
            <label
              key={v}
              className={`relative inline-flex min-h-8 min-w-16 cursor-pointer items-center justify-center rounded px-3 text-sm has-[:focus-visible]:outline-2 has-[:focus-visible]:outline-blocked ${
                window === v ? "bg-panel2 font-semibold text-ink" : "text-muted hover:text-ink"
              }`}
            >
              <input
                type="radio"
                name="window"
                value={v}
                checked={window === v}
                onChange={() => setWindow(v)}
                className="sr-only"
              />
              {WINDOW_LABEL[v]}
            </label>
          ))}
        </div>
      </fieldset>

      {stats.isPending ? (
        <Loading label="Loading statistics" />
      ) : stats.isError ? (
        <ErrorState error={stats.error} onRetry={() => void stats.refetch()} />
      ) : (
        <OverviewBody stats={stats.data} anim={!reduced} health={health.data} window={window} />
      )}
    </>
  );
}

function OverviewBody({
  stats: s,
  anim,
  health: h,
  window,
}: {
  stats: Stats;
  anim: boolean;
  health: Health | undefined;
  window: Window;
}) {
    const t = totals(s);
    const cats = categoryRows(s);
    const series = s.series.map((b) => ({ ...b, label: window === "1h" ? fmtHM(b.start) : fmtShort(b.start) }));
    const ips = s.top_ips.slice(0, 10);
    const lost = h ? h.events_dropped + h.events_failed : undefined;
    return (
      <>
        <dl className="mb-6 grid grid-cols-2 gap-3 lg:grid-cols-5" aria-label={`Key numbers, ${WINDOW_LABEL[window].toLowerCase()}`}>
          <KpiTile label="Requests" value={fmtNum(t.total)} />
          <KpiTile label="Blocked" value={fmtNum(t.blocked)} tone="blocked" />
          <KpiTile label="Would block" value={fmtNum(t.wouldBlock)} tone="would" note="detect mode" />
          <KpiTile label="Block rate" value={t.blockRate} />
          <KpiTile
            label="Events dropped"
            value={lost === undefined ? "–" : fmtNum(lost)}
            note={lost === undefined ? "health unavailable" : "since gateway start"}
          />
        </dl>

        <div className="grid gap-4 xl:grid-cols-2">
          <div className="xl:col-span-2">
            <ChartCard
              title="Allowed vs blocked over time"
              summary={seriesSummary(s)}
              empty={t.total === 0}
              rows={series}
              rowKey={(r) => r.start}
              columns={[
                { header: "Bucket start", cell: (r) => fmtShort(r.start) },
                { header: "Allowed", cell: (r) => fmtNum(r.allowed), numeric: true },
                { header: "Blocked", cell: (r) => fmtNum(r.blocked), numeric: true },
                { header: "Would block", cell: (r) => fmtNum(r.would_block), numeric: true },
              ]}
            >
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart accessibilityLayer={false} data={series} margin={{ top: 8, right: 8, left: -12, bottom: 0 }}>
                  <CartesianGrid stroke={colors.border} strokeDasharray="2 4" vertical={false} />
                  <XAxis dataKey="label" {...axis} minTickGap={24} />
                  <YAxis allowDecimals={false} {...axis} />
                  <Tooltip {...tooltipStyle} />
                  <Legend wrapperStyle={{ color: colors.muted, fontSize: 12 }} />
                  <Area isAnimationActive={anim} type="monotone" dataKey="allowed" name="Allowed" stackId="1" stroke={colors.allowed} fill={colors.allowed} fillOpacity={0.25} />
                  <Area isAnimationActive={anim} type="monotone" dataKey="blocked" name="Blocked" stackId="1" stroke={colors.blocked} fill={colors.blocked} fillOpacity={0.45} />
                  <Area isAnimationActive={anim} type="monotone" dataKey="would_block" name="Would block" stroke={colors.wouldBlock} strokeDasharray="5 4" fill="none" />
                </AreaChart>
              </ResponsiveContainer>
            </ChartCard>
          </div>

          <ChartCard
            title="Attacks by category"
            summary={categorySummary(s)}
            empty={cats.length === 0}
            rows={cats}
            rowKey={(r) => r.category}
            columns={[
              { header: "Category", cell: (r) => r.label },
              { header: "Matches", cell: (r) => fmtNum(r.count), numeric: true },
            ]}
          >
            <ResponsiveContainer width="100%" height="100%">
              <BarChart accessibilityLayer={false} data={cats} layout="vertical" margin={{ top: 4, right: 16, left: 8, bottom: 0 }}>
                <CartesianGrid stroke={colors.border} strokeDasharray="2 4" horizontal={false} />
                <XAxis type="number" allowDecimals={false} {...axis} />
                <YAxis type="category" dataKey="label" width={140} {...axis} />
                <Tooltip {...tooltipStyle} cursor={{ fill: colors.panel2 }} />
                <Bar isAnimationActive={anim} dataKey="count" name="Matches" fill={colors.blocked} radius={[0, 3, 3, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </ChartCard>

          <ChartCard
            title="Top 10 client IPs"
            summary={ipSummary(s)}
            empty={ips.length === 0}
            rows={ips}
            rowKey={(r) => r.ip}
            columns={[
              { header: "IP", cell: (r) => <span className="font-mono">{r.ip}</span> },
              { header: "Requests", cell: (r) => fmtNum(r.total), numeric: true },
              { header: "Blocked", cell: (r) => fmtNum(r.blocked), numeric: true },
            ]}
          >
            <ResponsiveContainer width="100%" height="100%">
              <BarChart accessibilityLayer={false} data={ips.map((r) => ({ ...r, passed: r.total - r.blocked }))} layout="vertical" margin={{ top: 4, right: 16, left: 8, bottom: 0 }}>
                <CartesianGrid stroke={colors.border} strokeDasharray="2 4" horizontal={false} />
                <XAxis type="number" allowDecimals={false} {...axis} />
                <YAxis type="category" dataKey="ip" width={120} {...axis} tick={{ ...axis.tick, fontFamily: "IBM Plex Mono" }} />
                <Tooltip {...tooltipStyle} cursor={{ fill: colors.panel2 }} />
                <Legend wrapperStyle={{ color: colors.muted, fontSize: 12 }} />
                <Bar isAnimationActive={anim} dataKey="passed" name="Not blocked" stackId="ip" fill={colors.allowed} />
                <Bar isAnimationActive={anim} dataKey="blocked" name="Blocked" stackId="ip" fill={colors.blocked} />
              </BarChart>
            </ResponsiveContainer>
          </ChartCard>
        </div>
      </>
    );
  }
