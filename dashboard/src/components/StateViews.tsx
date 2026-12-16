// Loading, empty and error states shared by every page.
import { ApiDownError, ApiError } from "../api/client";
import { DownIcon, RetryIcon, WarnIcon } from "./icons";

export function Loading({ label = "Loading" }: { label?: string }) {
  return (
    <div role="status" className="flex flex-col gap-2 py-6" aria-live="polite">
      <span className="text-sm text-muted">{label}…</span>
      <div className="h-3 w-2/3 animate-pulse rounded bg-panel2" />
      <div className="h-3 w-1/2 animate-pulse rounded bg-panel2" />
    </div>
  );
}

export function Empty({ title, hint }: { title: string; hint?: string }) {
  return (
    <div className="rounded border border-dashed border-line px-4 py-8 text-center">
      <p className="font-medium">{title}</p>
      {hint && <p className="mt-1 text-sm text-muted">{hint}</p>}
    </div>
  );
}

/** Error panel. Explains "API down" in plain words; shows the API's message otherwise. */
export function ErrorState({ error, onRetry }: { error: unknown; onRetry?: () => void }) {
  const down = error instanceof ApiDownError;
  const title = down ? "Can't reach the gateway admin API" : "Something went wrong";
  let detail = "Unexpected error.";
  if (down) {
    detail =
      "Is the gateway running? In development the dashboard expects it on 127.0.0.1:9090 and ADMIN_TOKEN in dashboard/.env to match the gateway's.";
  } else if (error instanceof ApiError) {
    detail =
      error.status === 401
        ? "The dashboard's server-side token was rejected by the gateway. Check ADMIN_TOKEN."
        : error.message;
  }
  const Icon = down ? DownIcon : WarnIcon;
  return (
    <div role="alert" className="rounded border border-blocked/50 bg-panel px-4 py-4">
      <p className="flex items-center gap-2 font-medium text-blocked">
        <Icon />
        {title}
      </p>
      <p className="mt-1 text-sm text-muted">{detail}</p>
      {onRetry && (
        <button
          type="button"
          onClick={onRetry}
          className="mt-3 inline-flex min-h-8 items-center gap-1.5 rounded border border-line px-3 text-sm hover:bg-panel2"
        >
          <RetryIcon width={14} height={14} />
          Retry
        </button>
      )}
    </div>
  );
}
