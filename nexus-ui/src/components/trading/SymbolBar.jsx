import { theme } from '../../theme';

// Symbol selector on the left, live price of the selected symbol on the right.
export function SymbolBar({ symbols, activeSymbol, onSelect, currentPrice }) {
  return (
    <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', backgroundColor: theme.panel, padding: '15px 25px', borderRadius: '8px', marginBottom: '20px', border: `1px solid ${theme.border}` }}>
      <div style={{ display: 'flex', gap: '10px' }}>
        {symbols.map(sym => {
          const active = activeSymbol === sym;
          return (
            <button
              key={sym}
              onClick={() => onSelect(sym)}
              style={{
                padding: '8px 16px',
                backgroundColor: active ? theme.accent : 'transparent',
                color: active ? '#fff' : theme.textMuted,
                border: `1px solid ${active ? theme.accent : theme.border}`,
                borderRadius: '6px',
                cursor: 'pointer',
                fontWeight: '600',
                transition: 'all 0.2s'
              }}
            >
              {sym}
            </button>
          );
        })}
      </div>

      <div style={{ textAlign: 'right' }}>
        <div style={{ fontSize: '12px', color: theme.textMuted, textTransform: 'uppercase', letterSpacing: '1px', marginBottom: '4px' }}>
          {activeSymbol} / USD
        </div>
        <div style={{ fontSize: '28px', fontWeight: 'bold', color: currentPrice > 0 ? theme.buy : theme.textMuted }}>
          {currentPrice > 0 ? `$${currentPrice.toFixed(2)}` : '---'}
        </div>
      </div>
    </div>
  );
}
