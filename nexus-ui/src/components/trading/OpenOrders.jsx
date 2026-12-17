import { useState } from 'react';
import { API_URL, authHeaders } from '../../config';
import { formatDateTime, formatPrice, formatQty, formatUSD } from '../../format';
import { Spinner } from '../Spinner';

// The signed-in user's open orders across all symbols, with a cancel button
// on each. The selected symbol's orders come first, then newest first.
export function OpenOrders({ user, symbol, orders, loading, onChanged, onLoginClick }) {
  const [cancellingId, setCancellingId] = useState(null);
  const [error, setError] = useState(null);

  const cancel = async (id) => {
    setCancellingId(id);
    setError(null);
    try {
      const res = await fetch(`${API_URL}/orders/${id}/cancel`, { method: 'POST', headers: authHeaders() });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error || 'The order could not be cancelled.');
      }
      onChanged();
    } catch (err) {
      setError(err.message);
    } finally {
      setCancellingId(null);
    }
  };

  const sorted = [...orders].sort((a, b) =>
    (b.symbol === symbol) - (a.symbol === symbol) || new Date(b.created_at) - new Date(a.created_at)
  );

  let body;
  if (!user) {
    body = (
      <div className="table-empty">
        <button type="button" className="link-btn" onClick={onLoginClick}>Log in</button> to see your open orders here.
      </div>
    );
  } else if (loading && orders.length === 0) {
    body = <div className="table-empty"><Spinner /></div>;
  } else if (sorted.length === 0) {
    body = <div className="table-empty">No open orders. Orders that don't fill right away rest in the book and show up here.</div>;
  } else {
    body = (
      <table className="table table--compact">
        <thead>
          <tr>
            <th>Placed</th><th>Symbol</th><th>Side</th><th className="r">Price</th>
            <th className="r">Filled / Qty</th><th className="r">Remaining value</th><th className="r" />
          </tr>
        </thead>
        <tbody>
          {sorted.map(o => {
            const filled = o.filled_quantity ?? 0;
            return (
              <tr key={o.id}>
                <td className="muted num">{formatDateTime(o.created_at)}</td>
                <td><strong>{o.symbol}</strong></td>
                <td className={o.order_type === 'BUY' ? 'up' : 'down'}>{o.order_type === 'BUY' ? 'Buy' : 'Sell'}</td>
                <td className="r num">{formatPrice(o.price)}</td>
                <td className="r num">{formatQty(filled)} / {formatQty(o.quantity)}</td>
                <td className="r num">{formatUSD((o.quantity - filled) * o.price)}</td>
                <td className="r">
                  <button
                    type="button"
                    className="icon-btn"
                    onClick={() => cancel(o.id)}
                    disabled={cancellingId === o.id}
                    aria-label={`Cancel ${o.order_type.toLowerCase()} ${o.symbol} order`}
                    title="Cancel order"
                  >
                    <svg width="10" height="10" viewBox="0 0 14 14" aria-hidden="true">
                      <path d="M2 2l10 10M12 2L2 12" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" />
                    </svg>
                  </button>
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    );
  }

  return (
    <section className="panel area-orders">
      <div className="panel__head">
        <h2 className="panel__title">Open orders</h2>
        <span className="panel__meta num">{orders.length ? `${orders.length} resting in the book` : ''}</span>
      </div>
      {error && <div className="panel__body" style={{ paddingBottom: 0 }}><div className="alert alert--error">{error}</div></div>}
      <div className="scroll-body table-wrap">{body}</div>
    </section>
  );
}
