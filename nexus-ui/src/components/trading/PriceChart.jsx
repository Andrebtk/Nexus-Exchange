import { LineChart, Line, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid } from 'recharts';
import { theme } from '../../theme';
import { Spinner } from '../Spinner';

const axisTick = { fill: theme.textMuted, fontSize: 11 };

// Step chart of the recent mid-price, or a waiting state until data arrives.
export function PriceChart({ symbol, priceHistory, status }) {
  return (
    <section className="panel area-chart">
      <div className="panel__head">
        <h2 className="panel__title">{symbol} mid price</h2>
        <span className="panel__meta">Last 30 updates · 1s interval</span>
      </div>
      <div className="chart">
        {priceHistory.length > 1 ? (
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={priceHistory} margin={{ top: 4, right: 0, bottom: 0, left: 12 }}>
              <CartesianGrid vertical={false} stroke={theme.border} />
              <XAxis dataKey="time" tick={axisTick} stroke={theme.border} tickLine={false} tickMargin={8} minTickGap={24} />
              <YAxis
                domain={['dataMin - 1', 'dataMax + 1']}
                allowDecimals={false}
                tickFormatter={(v) => `$${Math.round(v)}`}
                width={56}
                tick={axisTick}
                stroke={theme.border}
                tickLine={false}
                orientation="right"
              />
              <Tooltip
                formatter={(value) => [`$${value.toFixed(2)}`, 'Mid']}
                labelStyle={{ color: theme.textMuted }}
                contentStyle={{ background: theme.surface, border: `1px solid ${theme.borderStrong}`, borderRadius: 4, fontSize: 12 }}
                itemStyle={{ color: theme.text }}
                cursor={{ stroke: theme.borderStrong }}
              />
              <Line type="stepAfter" dataKey="price" stroke={theme.line} strokeWidth={1.5} dot={false} isAnimationActive={false} />
            </LineChart>
          </ResponsiveContainer>
        ) : (
          <div className="empty-state">
            <Spinner />
            <div>{status === 'offline' ? 'Cannot reach the server' : `Waiting for ${symbol} market data`}</div>
            <div className="empty-state__hint">
              The backend runs on a free hosting tier and sleeps when idle. The first load can take up to a minute.
            </div>
          </div>
        )}
      </div>
    </section>
  );
}
