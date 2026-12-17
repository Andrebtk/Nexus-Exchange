import { LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid } from 'recharts';
import { theme } from '../../theme';
import { Spinner } from '../Spinner';

// Step chart of the recent mid-price, or a loading message until there is data.
export function PriceChart({ symbol, priceHistory }) {
  return (
    <div style={{ width: '100%', height: 320, marginBottom: '20px', backgroundColor: theme.panel, borderRadius: '8px', padding: '20px', boxSizing: 'border-box', border: `1px solid ${theme.border}` }}>
      {priceHistory.length > 1 ? (
        <ResponsiveContainer width="100%" height="100%">
          <LineChart data={priceHistory}>
            <CartesianGrid strokeDasharray="3 3" vertical={false} stroke={theme.border} />
            <XAxis dataKey="time" tick={{ fontSize: 12, fill: theme.textMuted }} stroke={theme.border} tickMargin={10} />
            <YAxis
              domain={['dataMin - 1', 'dataMax + 1']}
              tickFormatter={(value) => `$${Math.round(value)}`}
              width={70}
              tick={{ fill: theme.textMuted, fontSize: 12 }}
              stroke={theme.border}
              orientation="right"
            />
            <Tooltip
              formatter={(value) => [`$${Math.round(value)}`, "Price"]}
              contentStyle={{ backgroundColor: theme.panel, border: `1px solid ${theme.border}`, color: '#fff', borderRadius: '4px' }}
            />
            <Line type="stepAfter" dataKey="price" stroke={theme.accent} strokeWidth={2} dot={false} isAnimationActive={false} />
          </LineChart>
        </ResponsiveContainer>
      ) : (
        <div style={{ height: '100%', display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center', color: theme.textMuted }}>
          <Spinner size={30} />
          <div style={{ marginTop: '12px' }}>Gathering market data for {symbol}... (Server starting up)</div>
        </div>
      )}
    </div>
  );
}
