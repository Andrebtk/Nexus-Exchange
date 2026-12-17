import { formatPrice, formatUSD } from '../../format';

// Symbol tabs plus the selected symbol's last trade, mid price, best bid/ask
// and spread. The last price is green or red by the direction of its tick.
export function InstrumentBar({ symbols, activeSymbol, onSelect, currentPrice, orderBook, trades = [] }) {
  const last = trades[0];
  const prev = trades.find(t => last && t.price !== last.price);
  const tick = last && prev ? (last.price > prev.price ? 'up' : 'down') : '';
  const bestBid = orderBook.bids?.[0]?.price;
  const bestAsk = orderBook.asks?.[0]?.price;
  const spread = bestBid != null && bestAsk != null ? bestAsk - bestBid : null;
  const dash = <span className="muted">—</span>;

  return (
    <div className="panel instrument">
      <div className="symbol-tabs" role="tablist" aria-label="Symbol">
        {symbols.map(sym => (
          <button
            key={sym}
            role="tab"
            aria-selected={sym === activeSymbol}
            className="symbol-tab"
            onClick={() => onSelect(sym)}
          >
            {sym}
          </button>
        ))}
      </div>

      <div className="stats">
        <div className="stat">
          <span className="stat__label">{activeSymbol} / USD · Last</span>
          <span className={`stat__value stat__value--lg num ${tick}`}>{last ? formatPrice(last.price) : dash}</span>
        </div>
        <div className="stat">
          <span className="stat__label">Mid</span>
          <span className="stat__value num">{currentPrice > 0 ? formatUSD(currentPrice) : dash}</span>
        </div>
        <div className="stat">
          <span className="stat__label">Best bid</span>
          <span className="stat__value num up">{bestBid != null ? formatPrice(bestBid) : dash}</span>
        </div>
        <div className="stat">
          <span className="stat__label">Best ask</span>
          <span className="stat__value num down">{bestAsk != null ? formatPrice(bestAsk) : dash}</span>
        </div>
        <div className="stat">
          <span className="stat__label">Spread</span>
          <span className="stat__value num">{spread != null ? formatPrice(spread) : dash}</span>
        </div>
      </div>
    </div>
  );
}
