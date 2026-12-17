const usd = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: 2 });
const usdWhole = new Intl.NumberFormat('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 0 });
const int = new Intl.NumberFormat('en-US');

// $1,234.50
export const formatUSD = (n) => usd.format(n ?? 0);

// $1,235 (prices on this exchange are whole dollars)
export const formatPrice = (n) => usdWhole.format(Math.round(n ?? 0));

// 1,234
export const formatQty = (n) => int.format(n ?? 0);

// +$12.00 / -$12.00
export const formatSigned = (n) => `${n > 0 ? '+' : n < 0 ? '-' : ''}${usd.format(Math.abs(n ?? 0))}`;

export const formatDateTime = (s) =>
  new Date(s).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' });
