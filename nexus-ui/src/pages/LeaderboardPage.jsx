import { useAuth } from '../context/useAuth';
import { API_URL } from '../config';
import { formatQty, formatSigned, formatUSD } from '../format';
import { usePolling } from '../hooks/usePolling';
import { Header } from '../components/trading/Header';
import { Footer } from '../components/Footer';
import { Spinner } from '../components/Spinner';

const pct = (n) => `${n > 0 ? '+' : ''}${n.toFixed(2)}%`;
const tone = (n) => (n > 0 ? 'up' : n < 0 ? 'down' : '');

// Traders ranked by total P&L, refreshed every 10 seconds.
function LeaderboardPage() {
  const { user, isAuthenticated, toggleAuthModal } = useAuth();
  const data = usePolling(`${API_URL}/leaderboard`, 10000);
  const traders = data?.traders ?? [];
  const me = isAuthenticated ? user?.username : null;
  const myEntry = me ? traders.find(t => t.username === me) : null;

  return (
    <div className="app">
      <Header />
      <main className="page page--narrow">
        <div className="page-head">
          <div>
            <h1>Leaderboard</h1>
            <p>
              Ranked by total P&amp;L: cash, shares valued at the best bid and cash held for open orders,
              minus the {formatUSD(data?.starting_balance ?? 100000)} every account starts with.
            </p>
          </div>
          {!isAuthenticated && (
            <button className="btn btn--primary" onClick={() => toggleAuthModal('register')}>Sign up to compete</button>
          )}
        </div>

        {myEntry && (
          <section className="panel" style={{ marginBottom: 16 }}>
            <div className="account-row">
              <div className="stat"><span className="stat__label">Your rank</span><span className="stat__value stat__value--lg num">#{myEntry.rank} of {traders.length}</span></div>
              <div className="stat"><span className="stat__label">Total P&amp;L</span><span className={`stat__value stat__value--lg num ${tone(myEntry.total_pl)}`}>{formatSigned(myEntry.total_pl)}</span></div>
              <div className="stat"><span className="stat__label">Return</span><span className={`stat__value stat__value--lg num ${tone(myEntry.return_pct)}`}>{pct(myEntry.return_pct)}</span></div>
              <div className="stat"><span className="stat__label">Equity</span><span className="stat__value stat__value--lg num">{formatUSD(myEntry.equity)}</span></div>
            </div>
          </section>
        )}

        <section className="panel">
          <div className="panel__head">
            <h2 className="panel__title">Top traders</h2>
            <span className="panel__meta">Updates every 10 seconds</span>
          </div>
          {data === null ? (
            <div className="table-empty"><Spinner /></div>
          ) : traders.length === 0 ? (
            <div className="table-empty">No one has traded yet. Place an order and take the top spot.</div>
          ) : (
            <div className="table-wrap">
              <table className="table">
                <thead>
                  <tr>
                    <th style={{ width: 56 }}>Rank</th>
                    <th>Trader</th>
                    <th className="r">Total P&amp;L</th>
                    <th className="r">Return</th>
                    <th className="r">Equity</th>
                    <th className="r">Filled orders</th>
                  </tr>
                </thead>
                <tbody>
                  {traders.map(t => (
                    <tr key={t.username} className={t.username === me ? 'row--me' : ''}>
                      <td className={`num rank rank--${t.rank}`}>{t.rank}</td>
                      <td>
                        <strong>{t.username}</strong>
                        {t.username === me && <span className="badge" style={{ marginLeft: 8 }}>You</span>}
                      </td>
                      <td className={`r num ${tone(t.total_pl)}`}>{formatSigned(t.total_pl)}</td>
                      <td className={`r num ${tone(t.return_pct)}`}>{pct(t.return_pct)}</td>
                      <td className="r num">{formatUSD(t.equity)}</td>
                      <td className="r num muted">{formatQty(t.filled_orders)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </main>
      <Footer />
    </div>
  );
}

export default LeaderboardPage;
