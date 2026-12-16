import { Link } from "react-router";
import { PageTitle } from "../components/Layout";

export function NotFound() {
  return (
    <>
      <PageTitle>Page not found</PageTitle>
      <Link to="/" className="underline">
        Back to the overview
      </Link>
    </>
  );
}
