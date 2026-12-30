import Link from "next/link";

export default function NotFound() {
  return (
    <div className="stack">
      <h1>Page not found</h1>
      <p><Link href="/">Go to scenarios</Link></p>
    </div>
  );
}
