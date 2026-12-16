// Renders the real app routes at a given URL with a fresh React Query cache and no
// retries (so error states appear immediately).
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import { useEffect, type ReactNode } from "react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { AppRoutes } from "../src/App";

export const location = { current: "" };

function LocationSpy() {
  const l = useLocation();
  useEffect(() => {
    location.current = l.pathname + l.search;
  }, [l]);
  return null;
}

export function renderAt(url: string, ui?: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false, refetchInterval: false, refetchOnWindowFocus: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <MemoryRouter initialEntries={[url]}>
        <LocationSpy />
        {ui ?? <AppRoutes />}
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

export { Route, Routes };
