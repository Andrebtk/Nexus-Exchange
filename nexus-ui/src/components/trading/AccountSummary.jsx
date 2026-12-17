import { formatSigned, formatUSD } from '../../format';

// Cash and realized profit and loss for the signed-in user.
export function AccountSummary({ user, profitLoss }) {
  const { profit, loss, net, loading } = profitLoss;
  const show = (v) => (loading ? <span className="muted">—</span> : v);

  return (
    <section className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Account</h2>
        <span className="panel__meta">Realized P&amp;L</span>
      </div>
      <div className="account-row">
        <div className="stat">
          <span className="stat__label">Cash balance</span>
          <span className="stat__value stat__value--lg num">{formatUSD(user.balance)}</span>
        </div>
        <div className="stat">
          <span className="stat__label">Realized gains</span>
          <span className="stat__value stat__value--lg num">{show(formatUSD(profit))}</span>
        </div>
        <div className="stat">
          <span className="stat__label">Realized losses</span>
          <span className="stat__value stat__value--lg num">{show(formatUSD(Math.abs(loss)))}</span>
        </div>
        <div className="stat">
          <span className="stat__label">Net P&amp;L</span>
          <span className={`stat__value stat__value--lg num ${net > 0 ? 'up' : net < 0 ? 'down' : ''}`}>{show(formatSigned(net))}</span>
        </div>
      </div>
    </section>
  );
}
