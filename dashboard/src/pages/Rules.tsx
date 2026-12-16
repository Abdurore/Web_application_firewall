// Rules: the active rule set (read-only), grouped by category.
import { useRules } from "../api/queries";
import type { Rule } from "../api/types";
import { CheckIcon, BlockIcon } from "../components/icons";
import { PageTitle } from "../components/Layout";
import { Empty, ErrorState, Loading } from "../components/StateViews";
import { categoryLabel } from "../lib/format";

export function groupByCategory(rules: Rule[]): [string, Rule[]][] {
  const groups = new Map<string, Rule[]>();
  for (const r of rules) groups.set(r.category, [...(groups.get(r.category) ?? []), r]);
  return [...groups.entries()].sort(([a], [b]) => a.localeCompare(b));
}

export function Rules() {
  const q = useRules();
  return (
    <>
      <PageTitle sub="Loaded from gateway/rules.yaml (hot-reloaded). Read-only here; editing comes in weeks 5-6.">Rules</PageTitle>
      {q.isPending ? (
        <Loading label="Loading rules" />
      ) : q.isError ? (
        <ErrorState error={q.error} onRetry={() => void q.refetch()} />
      ) : q.data.rules.length === 0 ? (
        <Empty title="No rules loaded" />
      ) : (
        <div className="flex flex-col gap-6">
          {groupByCategory(q.data.rules).map(([cat, list]) => (
            <section key={cat} aria-labelledby={`cat-${cat}`}>
              <h2 id={`cat-${cat}`} className="mb-2 text-base font-semibold">
                {categoryLabel(cat)} <span className="font-normal text-muted">({list.length} rules)</span>
              </h2>
              <div className="overflow-x-auto rounded-lg border border-line bg-panel">
                <table className="w-full text-left text-sm tabular">
                  <caption className="sr-only">{categoryLabel(cat)} rules</caption>
                  <thead>
                    <tr className="border-b border-line text-xs text-muted">
                      <th scope="col" className="px-3 py-2 font-medium">ID</th>
                      <th scope="col" className="px-3 py-2 font-medium">Name</th>
                      <th scope="col" className="px-3 py-2 text-right font-medium">Score</th>
                      <th scope="col" className="px-3 py-2 font-medium">Status</th>
                      <th scope="col" className="px-3 py-2 font-medium">Applies to</th>
                      <th scope="col" className="px-3 py-2 font-medium">Pattern</th>
                    </tr>
                  </thead>
                  <tbody>
                    {list.map((r) => (
                      <tr key={r.id} className="border-b border-line/50 align-top">
                        <td className="whitespace-nowrap px-3 py-2 font-mono text-xs">{r.id}</td>
                        <td className="px-3 py-2">{r.name}</td>
                        <td className="px-3 py-2 text-right">{r.score}</td>
                        <td className="whitespace-nowrap px-3 py-2">
                          {r.enabled ? (
                            <span className="inline-flex items-center gap-1 text-ok"><CheckIcon width={14} height={14} />Enabled</span>
                          ) : (
                            <span className="inline-flex items-center gap-1 text-muted"><BlockIcon width={14} height={14} />Disabled</span>
                          )}
                        </td>
                        <td className="px-3 py-2 text-muted">{r.targets?.length ? r.targets.join(", ") : "all inputs"}</td>
                        <td className="px-3 py-2">
                          <code className="font-mono text-xs break-all">{r.pattern}</code>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          ))}
        </div>
      )}
    </>
  );
}
