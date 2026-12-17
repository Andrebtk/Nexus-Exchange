import { useLayoutEffect, useRef, useState } from 'react';
import { formatAxisPrice, formatPrice, formatQty } from '../../format';

// Layout of the drawing, in pixels.
const AXIS_W = 56;     // price axis on the right
const TIME_H = 22;     // time axis at the bottom
const TOP = 28;        // room for the OHLC legend
const VOL_SHARE = 0.2; // share of the plot height used by volume bars
const GAP = 6;         // between the price and volume panes
const MIN_SLOT = 5;    // narrowest candle slot; older candles drop off
const MAX_SLOT = 14;   // widest candle slot, so a few candles don't turn into blocks

// A round step for the price axis giving about `target` grid lines.
function niceStep(range, target = 5) {
  const raw = range / target;
  const mag = 10 ** Math.floor(Math.log10(raw));
  const step = [1, 2, 2.5, 5, 10].map(m => m * mag).find(s => s >= raw) ?? 10 * mag;
  return Math.max(1, step); // prices are in cents
}

function formatTime(unixSeconds, withSeconds) {
  return new Date(unixSeconds * 1000).toLocaleTimeString([], {
    hour: '2-digit', minute: '2-digit', second: withSeconds ? '2-digit' : undefined, hour12: false
  });
}

function useSize(ref) {
  const [size, setSize] = useState({ width: 0, height: 0 });
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([entry]) => {
      const { width, height } = entry.contentRect;
      setSize({ width: Math.floor(width), height: Math.floor(height) });
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [ref]);
  return size;
}

// Candlestick chart with volume, drawn as SVG. Candles are right-aligned so
// the newest sits by the price axis. Hovering shows that candle's values.
export function CandleChart({ candles, intervalSeconds }) {
  const boxRef = useRef(null);
  const { width, height } = useSize(boxRef);
  const [hover, setHover] = useState(null); // { index, y }

  const plotW = Math.max(0, width - AXIS_W);
  const plotH = Math.max(0, height - TIME_H - TOP);
  const priceH = plotH * (1 - VOL_SHARE) - GAP;
  const volTop = TOP + priceH + GAP;
  const volH = plotH * VOL_SHARE;

  const count = Math.min(candles.length, Math.floor(plotW / MIN_SLOT));
  const data = count > 0 ? candles.slice(-count) : [];
  const slot = count > 0 ? Math.min(MAX_SLOT, plotW / count) : MAX_SLOT;
  const bodyW = Math.max(1, slot * 0.65);
  const xAt = (i) => plotW - (data.length - i - 0.5) * slot;

  let lo = Infinity, hi = -Infinity, maxVol = 1;
  for (const c of data) {
    lo = Math.min(lo, c.low);
    hi = Math.max(hi, c.high);
    maxVol = Math.max(maxVol, c.volume);
  }
  const pad = Math.max(5, (hi - lo) * 0.08); // at least 5 cents
  const yMin = lo - pad;
  const yMax = hi + pad;
  const yAt = (p) => TOP + ((yMax - p) / (yMax - yMin)) * priceH;
  const priceAt = (y) => yMax - ((y - TOP) / priceH) * (yMax - yMin);

  const step = niceStep(yMax - yMin);
  const ticks = [];
  for (let p = Math.ceil(yMin / step) * step; p <= yMax; p += step) ticks.push(p);

  // Time labels about every 80px, counted back from the newest candle.
  const labelEvery = Math.max(1, Math.ceil(80 / slot));
  const withSeconds = intervalSeconds < 60;

  const last = data.at(-1);
  const shown = hover ? data[hover.index] : last;

  const onMove = (e) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const x = e.clientX - rect.left;
    const y = e.clientY - rect.top;
    if (x > plotW || y < TOP || y > TOP + plotH || data.length === 0) {
      setHover(null);
      return;
    }
    const index = data.length - 1 - Math.floor((plotW - x) / slot);
    setHover(index >= 0 ? { index, y } : null);
  };

  return (
    <div className="candle-chart" ref={boxRef}>
      {width > 0 && data.length > 0 && (
        <>
          {shown && (
            <div className="candle-legend num">
              <span>{formatTime(shown.time, withSeconds)}</span>
              <span>O <b>{formatPrice(shown.open)}</b></span>
              <span>H <b>{formatPrice(shown.high)}</b></span>
              <span>L <b>{formatPrice(shown.low)}</b></span>
              <span>C <b className={shown.close >= shown.open ? 'up' : 'down'}>{formatPrice(shown.close)}</b></span>
              <span>Vol <b>{formatQty(shown.volume)}</b></span>
            </div>
          )}

          <svg width={width} height={height} onMouseMove={onMove} onMouseLeave={() => setHover(null)} role="img" aria-label="Price chart">
            {/* Price grid and axis */}
            {ticks.map(p => (
              <g key={p}>
                <line className="cc-grid" x1={0} x2={plotW} y1={yAt(p)} y2={yAt(p)} />
                <text className="cc-axis" x={plotW + 8} y={yAt(p) + 4}>{formatAxisPrice(p)}</text>
              </g>
            ))}
            <line className="cc-grid" x1={0} x2={plotW} y1={volTop - GAP / 2} y2={volTop - GAP / 2} />
            <line className="cc-border" x1={plotW} x2={plotW} y1={TOP} y2={TOP + plotH} />

            {/* Candles and volume */}
            {data.map((c, i) => {
              const x = xAt(i);
              const up = c.close >= c.open;
              const top = yAt(Math.max(c.open, c.close));
              const bodyH = Math.max(1, yAt(Math.min(c.open, c.close)) - top);
              const vh = (c.volume / maxVol) * volH;
              return (
                <g key={c.time} className={up ? 'cc-up' : 'cc-down'}>
                  <line x1={x} x2={x} y1={yAt(c.high)} y2={yAt(c.low)} />
                  <rect x={x - bodyW / 2} y={top} width={bodyW} height={bodyH} />
                  <rect className="cc-vol" x={x - bodyW / 2} y={volTop + volH - vh} width={bodyW} height={vh} />
                </g>
              );
            })}

            {/* Time axis */}
            {data.map((c, i) => (data.length - 1 - i) % labelEvery === 0 && xAt(i) > 24 && (
              <text key={c.time} className="cc-axis" x={xAt(i)} y={height - 6} textAnchor="middle">
                {formatTime(c.time, withSeconds)}
              </text>
            ))}

            {/* Last price */}
            {last && (
              <g className={last.close >= last.open ? 'cc-up' : 'cc-down'}>
                <line className="cc-last" x1={0} x2={plotW} y1={yAt(last.close)} y2={yAt(last.close)} />
                <rect className="cc-tag" x={plotW + 1} y={yAt(last.close) - 9} width={AXIS_W - 2} height={18} rx={2} />
                <text className="cc-tag-text" x={plotW + 8} y={yAt(last.close) + 4}>{formatAxisPrice(last.close)}</text>
              </g>
            )}

            {/* Crosshair */}
            {hover && data[hover.index] && (
              <g className="cc-cross">
                <line x1={xAt(hover.index)} x2={xAt(hover.index)} y1={TOP} y2={TOP + plotH} />
                {hover.y <= TOP + priceH && (
                  <>
                    <line x1={0} x2={plotW} y1={hover.y} y2={hover.y} />
                    <rect className="cc-cross-tag" x={plotW + 1} y={hover.y - 9} width={AXIS_W - 2} height={18} rx={2} />
                    <text className="cc-tag-text" x={plotW + 8} y={hover.y + 4}>{formatAxisPrice(priceAt(hover.y))}</text>
                  </>
                )}
              </g>
            )}
          </svg>
        </>
      )}
    </div>
  );
}
