import { useState } from 'react';
import { useCandles } from '../../hooks/useCandles';
import { CandleChart } from './CandleChart';
import { Spinner } from '../Spinner';

const INTERVALS = [
  { name: '5s', seconds: 5 },
  { name: '15s', seconds: 15 },
  { name: '1m', seconds: 60 },
  { name: '5m', seconds: 300 },
  { name: '15m', seconds: 900 },
];
const INTERVAL_KEY = 'chartInterval';

// Candlestick chart of a symbol's trades with an interval picker.
export function ChartPanel({ symbol, status }) {
  const [interval, setChartInterval] = useState(() => {
    const saved = localStorage.getItem(INTERVAL_KEY);
    return INTERVALS.some(i => i.name === saved) ? saved : '5s';
  });
  const { candles, loaded } = useCandles(symbol, interval);
  const seconds = INTERVALS.find(i => i.name === interval).seconds;

  const choose = (name) => {
    setChartInterval(name);
    localStorage.setItem(INTERVAL_KEY, name);
  };

  let body;
  if (candles.length > 0) {
    body = <CandleChart candles={candles} intervalSeconds={seconds} />;
  } else if (!loaded) {
    body = (
      <div className="empty-state">
        <Spinner />
        <div>{status === 'offline' ? 'Cannot reach the server' : `Loading ${symbol} trades`}</div>
        <div className="empty-state__hint">
          The backend runs on a free hosting tier and sleeps when idle. The first load can take up to a minute.
        </div>
      </div>
    );
  } else {
    body = (
      <div className="empty-state">
        <div>No {symbol} trades yet</div>
        <div className="empty-state__hint">Candles appear here as soon as orders start to match.</div>
      </div>
    );
  }

  return (
    <section className="panel area-chart">
      <div className="panel__head">
        <h2 className="panel__title">{symbol} · Price</h2>
        <div className="seg-tabs" role="group" aria-label="Candle interval">
          {INTERVALS.map(i => (
            <button key={i.name} type="button" className="seg-tab" aria-pressed={i.name === interval} onClick={() => choose(i.name)}>
              {i.name}
            </button>
          ))}
        </div>
      </div>
      <div className="chart">{body}</div>
    </section>
  );
}
