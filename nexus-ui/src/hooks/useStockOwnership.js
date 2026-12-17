import { useState, useEffect, useCallback } from 'react';
import { API_URL, authHeaders } from '../config';

// Polls how many shares of each symbol the logged-in user can sell.
// Call refresh() after placing an order to update right away.
export function useStockOwnership(userId) {
  const [stockOwnership, setStockOwnership] = useState({});

  const refresh = useCallback(async () => {
    if (!userId) return;
    try {
      const res = await fetch(`${API_URL}/auth/stock-ownership`, { headers: authHeaders() });
      if (res.ok) {
        const data = await res.json();
        setStockOwnership(data.stock_ownership || {});
      }
    } catch (err) {
      console.error("Failed to fetch stock ownership:", err);
    }
  }, [userId]);

  useEffect(() => {
    if (!userId) {
      setStockOwnership({});
      return;
    }
    refresh();
    const interval = setInterval(refresh, 10000);
    return () => clearInterval(interval);
  }, [userId, refresh]);

  return { stockOwnership, refresh };
}
