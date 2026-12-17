import { useState, useEffect, useCallback } from 'react';
import { API_URL, authHeaders } from '../config';

// Polls the logged-in user's open (resting or partly filled) orders.
// Call refresh() after placing or cancelling an order to update right away.
export function useActiveOrders(userId) {
  const [orders, setOrders] = useState([]);
  const [loading, setLoading] = useState(false);

  const refresh = useCallback(async () => {
    if (!userId) return;
    try {
      const res = await fetch(`${API_URL}/orders/active`, { headers: authHeaders() });
      if (res.ok) {
        const data = await res.json();
        setOrders(data.active_orders || []);
      }
    } catch (err) {
      console.error('Failed to fetch open orders:', err);
    } finally {
      setLoading(false);
    }
  }, [userId]);

  useEffect(() => {
    if (!userId) {
      setOrders([]);
      return;
    }
    setLoading(true);
    refresh();
    const interval = setInterval(refresh, 3000);
    return () => clearInterval(interval);
  }, [userId, refresh]);

  return { orders, loading, refresh };
}
