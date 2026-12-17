// Brand mark: two offset bars, a bid and an ask meeting at the spread.
export function Logo({ size = 20 }) {
  return (
    <svg width={size} height={size} viewBox="0 0 20 20" aria-hidden="true">
      <rect width="20" height="20" rx="4" fill="#e4e6ea" />
      <rect x="5" y="4" width="3.5" height="9" rx="0.75" fill="#0e1013" />
      <rect x="11.5" y="7" width="3.5" height="9" rx="0.75" fill="#0e1013" />
    </svg>
  );
}
