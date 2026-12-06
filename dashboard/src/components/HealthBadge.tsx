// Gateway health in the header: ok / degraded / down, always as icon + text.
import { useHealth } from "../api/queries";
import { CheckIcon, DownIcon, WarnIcon } from "./icons";

const view = {
  loading: { text: "Checking…", cls: "text-muted border-line", Icon: WarnIcon, tip: "" },
  ok: { text: "Healthy", cls: "text-ok border-ok/50", Icon: CheckIcon, tip: "Gateway and database are working." },
  degraded: {
    text: "Degraded",
    cls: "text-would border-would/60",
    Icon: WarnIcon,
    tip: "The gateway is still protecting traffic, but the database is unreachable: events are not being saved.",
  },
  down: {
    text: "API down",
    cls: "text-blocked border-blocked/60",
    Icon: DownIcon,
    tip: "The dashboard can't reach the gateway admin API.",
  },
  error: {
    text: "Health unknown",
    cls: "text-blocked border-blocked/60",
    Icon: WarnIcon,
    tip: "The health check returned an error.",
  },
} as const;

export function HealthBadge() {
  const { state } = useHealth();
  const v = view[state];
  return (
    <p
      className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs font-medium ${v.cls}`}
      title={v.tip}
    >
      <v.Icon width={14} height={14} />
      <span>
        <span className="sr-only">Gateway status: </span>
        {v.text}
      </span>
    </p>
  );
}
