// Money comes from the API as integer cents and stays in cents for any
// arithmetic; it is only divided into dollars here, for display.

const usd = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: 2 });
const int = new Intl.NumberFormat('en-US');

// 123450 -> $1,234.50
export const formatUSD = (cents) => usd.format((cents ?? 0) / 100);

// Prices are formatted like any other amount.
export const formatPrice = formatUSD;

// 1,234
export const formatQty = (n) => int.format(n ?? 0);

// +$12.00 / -$12.00
export const formatSigned = (cents) => `${cents > 0 ? '+' : cents < 0 ? '-' : ''}${formatUSD(Math.abs(cents ?? 0))}`;

// Short chart label: 15000 -> $150, 15025 -> $150.25
export const formatAxisPrice = (cents) => {
  const c = Math.round(cents);
  return `$${(c / 100).toFixed(c % 100 === 0 ? 0 : 2)}`;
};

// Parses a typed dollar amount ("150", "150.5", "150.25") into integer cents
// without floating-point arithmetic. Returns null if it is not a valid amount.
export function parseCents(text) {
  const m = /^(\d+)(?:\.(\d{0,2}))?$/.exec(text.trim());
  if (!m) return null;
  return Number(m[1]) * 100 + Number((m[2] ?? '').padEnd(2, '0'));
}

// Cents as a plain dollar string for an input field: 15025 -> "150.25"
export const centsToInput = (cents) => {
  const c = Math.round(cents);
  return `${Math.floor(c / 100)}.${String(c % 100).padStart(2, '0')}`;
};

export const formatDateTime = (s) =>
  new Date(s).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' });
