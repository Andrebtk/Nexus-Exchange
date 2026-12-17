import { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { useAuth } from '../context/useAuth';
import { API_URL, authHeaders } from '../config';
import { formatDateTime, formatPrice, formatQty, formatUSD } from '../format';
import { Header } from '../components/trading/Header';
import { Footer } from '../components/Footer';
import { Spinner } from '../components/Spinner';

async function getJSON(path, auth = true) {
  const res = await fetch(`${API_URL}${path}`, auth ? { headers: authHeaders() } : undefined);
  if (!res.ok) throw new Error(`${path} returned ${res.status}`);
  return res.json();
}

function Side({ type }) {
  return <span className={type === 'BUY' ? 'up' : 'down'}>{type === 'BUY' ? 'Buy' : 'Sell'}</span>;
}

function Status({ status }) {
  return <span className={`badge badge--${status}`}>{status.charAt(0).toUpperCase() + status.slice(1)}</span>;
}

function Section({ title, meta, children }) {
  return (
    <section className="panel">
      <div className="panel__head">
        <h2 className="panel__title">{title}</h2>
        {meta && <span className="panel__meta">{meta}</span>}
      </div>
      {children}
    </section>
  );
}

function Empty({ loading, error, children }) {
  if (loading) return <div className="table-empty"><Spinner /></div>;
  if (error) return <div className="table-empty down">{error}</div>;
  return <div className="table-empty">{children}</div>;
}

function ProfilePage() {
  const { user, setUser, loading: authLoading } = useAuth();
  const navigate = useNavigate();
  const [activeOrders, setActiveOrders] = useState([]);
  const [orderHistory, setOrderHistory] = useState([]);
  const [holdings, setHoldings] = useState({});
  const [prices, setPrices] = useState({});
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(null);
  const [cancellingId, setCancellingId] = useState(null);
  const [cancelError, setCancelError] = useState(null);

  useEffect(() => {
    // Wait for the session check to finish before deciding the user is logged out,
    // otherwise reloading /profile always bounces back to the home page.
    if (authLoading) return;
    if (!user || !user.id) {
      navigate('/');
      return;
    }

    const load = async () => {
      try {
        setLoading(true);
        setError(null);
        const [active, history, ownership, current] = await Promise.all([
          getJSON('/orders/active'),
          getJSON('/orders/history'),
          getJSON('/auth/stock-ownership'),
          getJSON('/current-prices', false).catch(() => ({}))
        ]);
        setActiveOrders(active.active_orders || []);
        setOrderHistory(history.order_history || []);
        setHoldings(ownership.stock_ownership || {});
        setPrices(current.current_prices || {});
      } catch (err) {
        console.error('Failed to load portfolio:', err);
        setError('Could not load your portfolio. Try reloading the page.');
      } finally {
        setLoading(false);
      }
    };

    load();
    // Reload only when the signed-in account changes, not on every balance update.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [user?.id, authLoading, navigate]);

  const handleCancelOrder = async (orderId) => {
    setCancellingId(orderId);
    setCancelError(null);
    try {
      const res = await fetch(`${API_URL}/orders/${orderId}/cancel`, { method: 'POST', headers: authHeaders() });
      if (!res.ok) {
        const data = await res.json().catch(() => ({}));
        throw new Error(data.error || 'The order could not be cancelled.');
      }
      setActiveOrders(prev => prev.filter(o => o.id !== orderId));
      const me = await getJSON('/auth/me');
      setUser(me.user);
    } catch (err) {
      setCancelError(err.message);
    } finally {
      setCancellingId(null);
    }
  };

  if (!user) {
    return (
      <div className="app">
        <Header />
        <main className="page page--narrow"><div className="table-empty"><Spinner /></div></main>
      </div>
    );
  }

  const positions = Object.entries(holdings).filter(([, qty]) => qty > 0);
  const positionsValue = positions.reduce((sum, [sym, qty]) => sum + qty * (prices[sym] || 0), 0);

  return (
    <div className="app">
      <Header />
      <main className="page page--narrow">
        <div className="page-head">
          <div>
            <h1>Portfolio</h1>
            <p>{user.username} · {user.email} · Member since {new Date(user.created_at).toLocaleDateString(undefined, { month: 'long', year: 'numeric' })}</p>
          </div>
        </div>

        <div className="stack">
          <section className="panel">
            <div className="account-row">
              <div className="stat">
                <span className="stat__label">Cash balance</span>
                <span className="stat__value stat__value--lg num">{formatUSD(user.balance)}</span>
              </div>
              <div className="stat">
                <span className="stat__label">Positions value</span>
                <span className="stat__value stat__value--lg num">{loading ? '—' : formatUSD(positionsValue)}</span>
              </div>
              <div className="stat">
                <span className="stat__label">Open orders</span>
                <span className="stat__value stat__value--lg num">{loading ? '—' : activeOrders.length}</span>
              </div>
              <div className="stat">
                <span className="stat__label">Total equity</span>
                <span className="stat__value stat__value--lg num">{loading ? '—' : formatUSD(user.balance + positionsValue)}</span>
              </div>
            </div>
          </section>

          <Section title="Positions" meta="Valued at the best bid">
            {positions.length === 0 ? (
              <Empty loading={loading} error={error}>You don't hold any shares yet.</Empty>
            ) : (
              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr><th>Symbol</th><th className="r">Shares available</th><th className="r">Price</th><th className="r">Market value</th></tr>
                  </thead>
                  <tbody>
                    {positions.map(([symbol, qty]) => (
                      <tr key={symbol}>
                        <td><strong>{symbol}</strong></td>
                        <td className="r num">{formatQty(qty)}</td>
                        <td className="r num">{prices[symbol] ? formatPrice(prices[symbol]) : '—'}</td>
                        <td className="r num">{prices[symbol] ? formatUSD(qty * prices[symbol]) : '—'}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Section>

          <Section title="Open orders" meta={activeOrders.length ? `${activeOrders.length} resting in the book` : null}>
            {cancelError && <div className="panel__body" style={{ paddingBottom: 0 }}><div className="alert alert--error">{cancelError}</div></div>}
            {activeOrders.length === 0 ? (
              <Empty loading={loading} error={error}>No open orders.</Empty>
            ) : (
              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr><th>Placed</th><th>Symbol</th><th>Side</th><th className="r">Price</th><th className="r">Filled / Qty</th><th className="r">Value</th><th className="r" /></tr>
                  </thead>
                  <tbody>
                    {activeOrders.map(order => (
                      <tr key={order.id}>
                        <td className="muted num">{formatDateTime(order.created_at)}</td>
                        <td><strong>{order.symbol}</strong></td>
                        <td><Side type={order.order_type} /></td>
                        <td className="r num">{formatPrice(order.price)}</td>
                        <td className="r num">{formatQty(order.filled_quantity ?? 0)} / {formatQty(order.quantity)}</td>
                        <td className="r num">{formatUSD(order.quantity * order.price)}</td>
                        <td className="r">
                          <button className="btn btn--sm" onClick={() => handleCancelOrder(order.id)} disabled={cancellingId === order.id}>
                            {cancellingId === order.id ? 'Cancelling…' : 'Cancel'}
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Section>

          <Section title="Order history" meta="Last 50 orders">
            {orderHistory.length === 0 ? (
              <Empty loading={loading} error={error}>Filled and cancelled orders will appear here.</Empty>
            ) : (
              <div className="table-wrap">
                <table className="table">
                  <thead>
                    <tr><th>Updated</th><th>Symbol</th><th>Side</th><th className="r">Price</th><th className="r">Filled / Qty</th><th className="r">Filled value</th><th>Status</th></tr>
                  </thead>
                  <tbody>
                    {orderHistory.map(order => (
                      <tr key={order.id}>
                        <td className="muted num">{formatDateTime(order.updated_at)}</td>
                        <td><strong>{order.symbol}</strong></td>
                        <td><Side type={order.order_type} /></td>
                        <td className="r num">{formatPrice(order.price)}</td>
                        <td className="r num">{formatQty(order.filled_quantity ?? 0)} / {formatQty(order.quantity)}</td>
                        <td className="r num">{formatUSD((order.filled_quantity ?? 0) * order.price)}</td>
                        <td><Status status={order.status} /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Section>
        </div>
      </main>
      <Footer />
    </div>
  );
}

export default ProfilePage;
