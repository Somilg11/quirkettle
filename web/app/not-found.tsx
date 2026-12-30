import Link from "next/link";
import { Logo } from "@/components/logo";

export default function NotFound() {
  return (
    <div className="grid justify-items-center gap-2 py-12 text-center">
      <Logo height={72} />
      <h1>Page not found</h1>
      <p><Link className="link" href="/dashboard">Go to the dashboard</Link></p>
    </div>
  );
}
