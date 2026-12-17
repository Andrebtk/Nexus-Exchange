import { useState, useEffect } from 'react';
import { API_URL, authHeaders } from '../config';

const EMPTY = { profit: 0, loss: 0, net: 0, loading: false, error: null };

// Polls the logged-in user's realized profit and loss every 5 seconds.
export function useProfitLoss(userId) {
  const [profitLoss, setProfitLoss] = useState(EMPTY);

  useEffect(() => {
    if (!userId) {
      setProfitLoss(EMPTY);
      return;
    }

    const fetchProfitLoss = async () => {
      try {
        const res = await fetch(`${API_URL}/profit-loss`, { headers: authHeaders() });
        if (res.ok) {
          const data = await res.json();
          setProfitLoss({ profit: data.profit, loss: data.loss, net: data.net, loading: false, error: null });
        } else {
          setProfitLoss(prev => ({ ...prev, loading: false, error: "Failed to fetch profit/loss data" }));
        }
      } catch (err) {
        console.error("Failed to fetch profit/loss:", err);
        setProfitLoss(prev => ({ ...prev, loading: false, error: "Failed to fetch profit/loss data" }));
      }
    };

    setProfitLoss(prev => ({ ...prev, loading: true, error: null }));
    fetchProfitLoss();
    const interval = setInterval(fetchProfitLoss, 5000);
    return () => clearInterval(interval);
  }, [userId]);

  return profitLoss;
}
