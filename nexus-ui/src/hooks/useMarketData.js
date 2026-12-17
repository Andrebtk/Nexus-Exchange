import { useState, useEffect } from 'react';
import { API_URL } from '../config';

// Polls the order book for a symbol every second. `status` is 'waiting' until the first
// response (the free-tier server may be waking up), then 'live', or 'offline'
// if a previously working connection fails.
export function useMarketData(symbol) {
  const [orderBook, setOrderBook] = useState({ bids: [], asks: [] });
  const [currentPrices, setCurrentPrices] = useState({});
  const [status, setStatus] = useState('waiting');

  useEffect(() => {
    const fetchOrderBook = async () => {
      try {
        const res = await fetch(`${API_URL}/book?symbol=${symbol}`);
        if (!res.ok) {
          setStatus(prev => (prev === 'live' ? 'offline' : prev));
          return;
        }
        const data = await res.json();
        setStatus('live');
        setOrderBook(data);

        const bestAsk = data.asks?.length > 0 ? data.asks[0].price : null;
        const bestBid = data.bids?.length > 0 ? data.bids[0].price : null;
        let midPrice = 0;
        if (bestAsk && bestBid) {
          midPrice = (bestAsk + bestBid) / 2;
        } else {
          midPrice = bestAsk || bestBid || 0;
        }
        if (midPrice <= 0) return;

        setCurrentPrices(prev => ({ ...prev, [symbol]: midPrice }));
      } catch (err) {
        console.error("Failed to fetch order book:", err);
        setStatus(prev => (prev === 'live' ? 'offline' : prev));
      }
    };

    fetchOrderBook();
    const interval = setInterval(fetchOrderBook, 1000);
    return () => clearInterval(interval);
  }, [symbol]);

  return {
    orderBook,
    currentPrice: currentPrices[symbol] || 0,
    status
  };
}
