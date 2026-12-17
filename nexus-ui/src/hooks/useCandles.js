import { API_URL } from '../config';
import { usePolling } from './usePolling';

// OHLCV candles for a symbol, oldest first, refreshed every 2 seconds.
export function useCandles(symbol, interval, limit = 240) {
  const data = usePolling(`${API_URL}/candles?symbol=${symbol}&interval=${interval}&limit=${limit}`, 2000);
  return { candles: data?.candles ?? [], loaded: data !== null };
}
