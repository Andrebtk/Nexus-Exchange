import { API_URL } from '../config';
import { usePolling } from './usePolling';

// A symbol's most recent trades, newest first, refreshed every second. With
// usersOnly, only trades involving a real user. Pass enabled=false to pause.
export function useTrades(symbol, { limit = 60, usersOnly = false, enabled = true } = {}) {
  const url = `${API_URL}/trades?symbol=${symbol}&limit=${limit}${usersOnly ? '&users=1' : ''}`;
  const data = usePolling(enabled ? url : null, 1000);
  return { trades: data?.trades ?? [], loaded: data !== null };
}
