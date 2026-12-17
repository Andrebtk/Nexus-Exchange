import { formatPrice, formatQty, formatUSD } from '../../format';

// Levels rendered per side. Each side shows as many as fit its height.
const LEVELS = 25;

// Adds a running total from the best price outwards.
function withTotals(levels) {
  let total = 0;
  return levels.slice(0, LEVELS).map(l => ({ ...l, total: (total += l.quantity) }));
}

function Row({ side, level, maxTotal }) {
  return (
    <div className={`book__row book__row--${side} mono`}>
      <div className="book__depth" style={{ width: `${(level.total / maxTotal) * 100}%` }} />
      <span className="book__price">{formatPrice(level.price)}</span>
      <span>{formatQty(level.quantity)}</span>
      <span className="muted">{formatQty(level.total)}</span>
    </div>
  );
}

// Asks above the spread (best ask nearest the middle), bids below.
export function OrderBook({ orderBook, currentPrice }) {
  const asks = withTotals(orderBook.asks || []);
  const bids = withTotals(orderBook.bids || []);
  const maxTotal = Math.max(asks.at(-1)?.total ?? 0, bids.at(-1)?.total ?? 0, 1);
  const spread = asks[0] && bids[0] ? asks[0].price - bids[0].price : null;

  return (
    <section className="panel area-book book">
      <div className="panel__head">
        <h2 className="panel__title">Order book</h2>
        <span className="panel__meta num">{asks.length} asks · {bids.length} bids</span>
      </div>

      <div className="book__row book__header">
        <span>Price (USD)</span>
        <span>Size</span>
        <span>Total</span>
      </div>

      <div className="book__side book__side--asks">
        {[...asks].reverse().map(level => (
          <Row key={`a${level.price}`} side="ask" level={level} maxTotal={maxTotal} />
        ))}
      </div>

      <div className="book__spread">
        <span className="book__mid num">{currentPrice > 0 ? formatUSD(currentPrice) : '—'}</span>
        <span className="panel__meta num">{spread != null ? `Spread ${formatPrice(spread)}` : 'No spread'}</span>
      </div>

      <div className="book__side book__side--bids">
        {bids.map(level => (
          <Row key={`b${level.price}`} side="bid" level={level} maxTotal={maxTotal} />
        ))}
      </div>
    </section>
  );
}
