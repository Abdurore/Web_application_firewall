export function KpiTile({ label, value, note, tone }: { label: string; value: string; note?: string; tone?: "blocked" | "would" }) {
  const color = tone === "blocked" ? "text-blocked" : tone === "would" ? "text-would" : "text-ink";
  return (
    <div className="rounded-lg border border-line bg-panel px-4 py-3">
      <dt className="text-xs font-medium uppercase tracking-wide text-muted">{label}</dt>
      <dd className={`mt-1 text-2xl font-semibold tabular ${color}`}>{value}</dd>
      {note && <dd className="mt-0.5 text-xs text-muted">{note}</dd>}
    </div>
  );
}
