/** A flat blue flame with a second flame cut out of its base. */
export function Logo({ height = 20 }: { height?: number }) {
  return (
    <svg width={height * 0.84} height={height} viewBox="9 1 82 98" aria-hidden="true">
      <path d="M40 2C63 13 56 32 66 45C70 41 72 35 71 28C84 39 90 52 90 65C90 81 80 93 65 98C72 88 71 77 62 69C61 74 59 77 56 79C57 66 53 56 43 49C44 62 30 69 30 82C30 88 32 94 36 98C20 93 10 81 10 66C10 48 26 41 34 28C39 20 42 11 40 2Z" fill="#1a7aff" />
    </svg>
  );
}
