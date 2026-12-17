import { theme, panelStyle } from '../../theme';

const MAX_LEVELS = 8;

function Level({ side, price, quantity }) {
  const color = side === 'Buy' ? theme.buy : theme.sell;
  return (
    <div style={{ display: 'flex', justifyContent: 'space-between', fontFamily: '"Roboto Mono", monospace', fontSize: '14px', margin: '6px 0' }}>
      <span style={{ flex: 1, textAlign: 'left', color, fontWeight: 'bold' }}>{side}</span>
      <span style={{ flex: 1, textAlign: 'center', color }}>{Math.round(price)}</span>
      <span style={{ flex: 1, textAlign: 'right', color: theme.textMain }}>{quantity}</span>
    </div>
  );
}

function Empty({ children }) {
  return <div style={{ fontSize: '13px', color: theme.textMuted, textAlign: 'center', margin: '10px 0' }}>{children}</div>;
}

// Best asks above the mid-price, best bids below it.
export function OrderBook({ orderBook, currentPrice }) {
  const asks = orderBook.asks || [];
  const bids = orderBook.bids || [];

  return (
    <div style={{ ...panelStyle, flex: '1 1 400px' }}>
      <h3 style={{ marginTop: 0, borderBottom: `1px solid ${theme.border}`, paddingBottom: '15px', fontSize: '16px' }}>Order Book</h3>

      <div style={{ display: 'flex', justifyContent: 'space-between', color: theme.textMuted, fontSize: '12px', marginBottom: '15px' }}>
        <span style={{ flex: 1, textAlign: 'left' }}>Side</span>
        <span style={{ flex: 1, textAlign: 'center' }}>Price (USD)</span>
        <span style={{ flex: 1, textAlign: 'right' }}>Amount</span>
      </div>

      <div style={{ marginBottom: '10px' }}>
        {asks.length > 0
          ? asks.slice(0, MAX_LEVELS).reverse().map(ask => <Level key={`ask-${ask.price}`} side="Sell" {...ask} />)
          : <Empty>No asks</Empty>}
      </div>

      <div style={{ textAlign: 'center', padding: '12px 0', borderTop: `1px dashed ${theme.border}`, borderBottom: `1px dashed ${theme.border}`, margin: '15px 0', color: currentPrice > 0 ? theme.textMain : theme.textMuted, fontSize: '18px', fontWeight: 'bold' }}>
        {currentPrice > 0 ? `$${Math.round(currentPrice)}` : 'Spread'}
      </div>

      <div>
        {bids.length > 0
          ? bids.slice(0, MAX_LEVELS).map(bid => <Level key={`bid-${bid.price}`} side="Buy" {...bid} />)
          : <Empty>No bids</Empty>}
      </div>
    </div>
  );
}
