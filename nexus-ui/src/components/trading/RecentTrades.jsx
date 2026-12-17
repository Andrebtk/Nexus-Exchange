import { useEffect, useRef, useState } from 'react';
import { formatPrice, formatQty } from '../../format';
import { useTrades } from '../../hooks/useTrades';

const time = (iso) => new Date(iso).toLocaleTimeString([], { hour12: false });

// Trade tape: the latest trades for a symbol, newest first. "All" shows every
// trade (passed in, already polled by the page); "Users" fetches only trades
// with a real user on at least one side. Price colour is the aggressor's side;
// new rows flash briefly.
export function RecentTrades({ symbol, trades: allTrades }) {
  const [tab, setTab] = useState('all');
  const usersOnly = tab === 'users';
  const userTrades = useTrades(symbol, { usersOnly: true, enabled: usersOnly });
  const trades = usersOnly ? userTrades.trades : allTrades;
  const loading = usersOnly && !userTrades.loaded;

  // Highest trade ID seen on the previous render, per view, so only trades
  // that arrive while watching flash (not the whole list on first load).
  const view = `${symbol}:${tab}`;
  const seen = useRef({ view, maxId: Infinity });
  if (seen.current.view !== view) seen.current = { view, maxId: Infinity };
  const prevMax = seen.current.maxId;

  useEffect(() => {
    if (loading) return;
    if (trades.length > 0) seen.current = { view, maxId: trades[0].id };
    else if (seen.current.maxId === Infinity) seen.current = { view, maxId: 0 };
  }, [view, trades, loading]);

  return (
    <section className="panel area-trades">
      <div className="panel__head">
        <h2 className="panel__title">Recent trades</h2>
        <div className="seg-tabs" role="group" aria-label="Which trades">
          <button type="button" className="seg-tab" aria-pressed={!usersOnly} onClick={() => setTab('all')} title="Every trade, including market-maker bots">All</button>
          <button type="button" className="seg-tab" aria-pressed={usersOnly} onClick={() => setTab('users')} title="Only trades with a real user on at least one side">Users</button>
        </div>
      </div>
      <div className="book__row book__header">
        <span>Price (USD)</span>
        <span>Size</span>
        <span>Time</span>
      </div>
      <div className="scroll-body">
        {loading ? (
          <div className="table-empty">Loading…</div>
        ) : trades.length === 0 ? (
          <div className="table-empty">{usersOnly ? `No user trades in ${symbol} yet. Place an order to be the first.` : 'No trades yet.'}</div>
        ) : (
          trades.map(t => (
            <div key={t.id} className={`book__row tape__row mono${t.id > prevMax ? ` tape__row--new-${t.side}` : ''}`}>
              <span className={t.side === 'buy' ? 'up' : 'down'}>{formatPrice(t.price)}</span>
              <span>{formatQty(t.quantity)}</span>
              <span className="muted">{time(t.time)}</span>
            </div>
          ))
        )}
      </div>
    </section>
  );
}
