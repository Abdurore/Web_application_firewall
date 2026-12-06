// Page frame: skip link, sidebar navigation (top bar on narrow screens), header with the
// health badge, and the <main> region each page renders into.
import { useEffect, useRef } from "react";
import { NavLink, Outlet, useLocation } from "react-router";
import { HealthBadge } from "./HealthBadge";
import { ShieldIcon } from "./icons";

const links = [
  { to: "/", label: "Overview", end: true },
  { to: "/live", label: "Live" },
  { to: "/events", label: "Events" },
  { to: "/rules", label: "Rules" },
];

export function Layout() {
  const { pathname } = useLocation();
  const mainRef = useRef<HTMLElement>(null);
  const lastPath = useRef(pathname);

  // After client-side navigation, move focus to the new page's heading so keyboard and
  // screen-reader users land on the content (a full page load does this for free).
  // Comparing with the previous path (not a "first render" flag) keeps this correct when
  // React StrictMode runs effects twice in development.
  useEffect(() => {
    if (lastPath.current === pathname) return;
    lastPath.current = pathname;
    mainRef.current?.querySelector("h1")?.focus();
  }, [pathname]);

  return (
    <div className="min-h-screen md:grid md:grid-cols-[13rem_1fr]">
      <a
        href="#main"
        className="sr-only focus:not-sr-only focus:fixed focus:left-2 focus:top-2 focus:z-50 focus:h-auto focus:w-auto focus:rounded focus:bg-panel2 focus:px-3 focus:py-2"
      >
        Skip to content
      </a>
      <header className="border-b border-line bg-panel md:min-h-screen md:border-b-0 md:border-r">
        <div className="flex items-center gap-2 px-4 py-4">
          <ShieldIcon width={20} height={20} className="text-blocked" />
          <span className="text-lg font-semibold tracking-tight">Sentinel</span>
        </div>
        <nav aria-label="Main">
          <ul className="flex gap-1 overflow-x-auto px-2 pb-2 md:flex-col md:px-2">
            {links.map((l) => (
              <li key={l.to}>
                <NavLink
                  to={l.to}
                  end={l.end}
                  className={({ isActive }) =>
                    `block min-h-9 rounded px-3 py-2 text-sm ${
                      isActive
                        ? "bg-panel2 font-semibold text-ink shadow-[inset_3px_0_0_var(--color-blocked)]"
                        : "text-muted hover:bg-panel2 hover:text-ink"
                    }`
                  }
                >
                  {l.label}
                </NavLink>
              </li>
            ))}
          </ul>
        </nav>
      </header>
      <div className="min-w-0">
        <section aria-label="Gateway status" className="flex items-center justify-end gap-3 border-b border-line px-4 py-2 md:px-8">
          <HealthBadge />
        </section>
        <main id="main" ref={mainRef} tabIndex={-1} className="px-4 py-6 outline-none md:px-8">
          <Outlet />
        </main>
      </div>
    </div>
  );
}

/** Page heading: focusable (tabIndex -1) so Layout can move focus to it. */
export function PageTitle({ children, sub }: { children: string; sub?: string }) {
  return (
    <div className="mb-6">
      <h1 tabIndex={-1} className="text-2xl font-semibold tracking-tight outline-none">
        {children}
      </h1>
      {sub && <p className="mt-1 text-sm text-muted">{sub}</p>}
    </div>
  );
}
