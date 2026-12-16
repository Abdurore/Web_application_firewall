// A chart with its text alternatives (WCAG 1.1.1): a one-sentence summary that is always
// visible, and the underlying numbers as a real table inside a <details> element.
// The chart itself is hidden from screen readers and takes no keyboard focus (charts pass
// accessibilityLayer={false} to Recharts): the summary and table say the same thing in a
// form assistive technology can actually read.
import type { ReactNode } from "react";

export interface Column<Row> {
  header: string;
  cell: (r: Row) => ReactNode;
  numeric?: boolean;
}

interface Props<Row> {
  title: string;
  summary: string;
  rows: Row[];
  columns: Column<Row>[];
  rowKey: (r: Row) => string;
  children: ReactNode; // the chart
  empty?: boolean;
}

export function ChartCard<Row>({ title, summary, rows, columns, rowKey, children, empty }: Props<Row>) {
  return (
    <section className="rounded-lg border border-line bg-panel p-4" aria-label={title}>
      <h2 className="text-base font-semibold">{title}</h2>
      <p className="mt-1 text-sm text-muted">{summary}</p>
      {empty ? (
        <p className="py-10 text-center text-sm text-muted">No data in this window yet.</p>
      ) : (
        <>
          <div className="mt-3 h-64" aria-hidden="true">
            {children}
          </div>
          <details className="mt-2 text-sm">
            <summary className="inline-flex min-h-6 cursor-pointer items-center text-muted hover:text-ink">
              View as table
            </summary>
            <div className="mt-2 max-h-72 overflow-auto">
              <table className="w-full text-left text-sm tabular">
                <caption className="sr-only">{title}</caption>
                <thead>
                  <tr className="border-b border-line text-muted">
                    {columns.map((c) => (
                      <th key={c.header} scope="col" className={`py-1 pr-3 font-medium ${c.numeric ? "text-right" : ""}`}>
                        {c.header}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {rows.map((r) => (
                    <tr key={rowKey(r)} className="border-b border-line/50">
                      {columns.map((c) => (
                        <td key={c.header} className={`py-1 pr-3 ${c.numeric ? "text-right" : ""}`}>
                          {c.cell(r)}
                        </td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </details>
        </>
      )}
    </section>
  );
}
