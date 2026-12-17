import { useEffect, useState } from 'react';

// Fetches url now and every `ms` milliseconds, keeping the last successful
// JSON response. Starts over (back to null) whenever url changes. Pass a null
// url to pause polling.
export function usePolling(url, ms) {
  const [state, setState] = useState({ url, data: null });

  useEffect(() => {
    if (!url) return;
    let cancelled = false;
    const load = async () => {
      try {
        const res = await fetch(url);
        if (!res.ok) return;
        const data = await res.json();
        if (!cancelled) setState({ url, data });
      } catch {
        // Server asleep or unreachable: keep the last data and try again.
      }
    };
    load();
    const id = setInterval(load, ms);
    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, [url, ms]);

  // Ignore data that belongs to the previous url while the new one loads.
  return state.url === url ? state.data : null;
}
