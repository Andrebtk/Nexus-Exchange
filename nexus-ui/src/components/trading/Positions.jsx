import { useEffect, useState } from 'react';
import { API_URL } from '../../config';
import { formatPrice, formatQty, formatUSD } from '../../format';

// Shares the user can sell in each symbol, valued at the current best bid.
export function Positions({ stockOwnership, onSelect }) {
  const [prices, setPrices] = useState({});

  useEffect(() => {
    const load = async () => {
      try {
        const res = await fetch(`${API_URL}/current-prices`);
        if (res.ok) setPrices((await res.json()).current_prices || {});
      } catch (err) {
        console.error('Failed to fetch prices:', err);
      }
    };
    load();
    const interval = setInterval(load, 10000);
    return () => clearInterval(interval);
  }, []);

  const rows = Object.entries(stockOwnership).filter(([, qty]) => qty > 0);
  const total = rows.reduce((sum, [sym, qty]) => sum + qty * (prices[sym] || 0), 0);

  return (
    <section className="panel panel--grow">
      <div className="panel__head">
        <h2 className="panel__title">Positions</h2>
        <span className="panel__meta num">{rows.length ? formatUSD(total) : 'At best bid'}</span>
      </div>
      <div className="scroll-body">
        {rows.length === 0 ? (
          <div className="table-empty">You don't hold any shares yet.</div>
        ) : (
          <table className="table table--compact">
            <thead>
              <tr><th>Symbol</th><th className="r">Shares</th><th className="r">Bid</th><th className="r">Value</th></tr>
            </thead>
            <tbody>
              {rows.map(([sym, qty]) => (
                <tr key={sym} onClick={() => onSelect(sym)} style={{ cursor: 'pointer' }} title={`Trade ${sym}`}>
                  <td><strong>{sym}</strong></td>
                  <td className="r num">{formatQty(qty)}</td>
                  <td className="r num">{prices[sym] ? formatPrice(prices[sym]) : '—'}</td>
                  <td className="r num">{prices[sym] ? formatUSD(qty * prices[sym]) : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
    </section>
  );
}
