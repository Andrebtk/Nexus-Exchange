import { useState } from 'react';
import { useAuth } from '../context/useAuth';
import { API_URL, SYMBOLS, authHeaders } from '../config';
import { useMarketData } from '../hooks/useMarketData';
import { useProfitLoss } from '../hooks/useProfitLoss';
import { useStockOwnership } from '../hooks/useStockOwnership';
import { useActiveOrders } from '../hooks/useActiveOrders';
import { useTrades } from '../hooks/useTrades';
import { Header } from '../components/trading/Header';
import { InstrumentBar } from '../components/trading/InstrumentBar';
import { ChartPanel } from '../components/trading/ChartPanel';
import { RecentTrades } from '../components/trading/RecentTrades';
import { AccountSummary } from '../components/trading/AccountSummary';
import { OrderBook } from '../components/trading/OrderBook';
import { OrderForm } from '../components/trading/OrderForm';
import { OpenOrders } from '../components/trading/OpenOrders';
import { Positions } from '../components/trading/Positions';
import { About } from '../components/trading/About';
import { Footer } from '../components/Footer';

const LAST_SYMBOL_KEY = 'lastVisitedSymbol';

function TradingPage() {
  const { user, toggleAuthModal, setUser, isAuthenticated } = useAuth();
  const currentUser = isAuthenticated ? user : null;

  const [activeSymbol, setActiveSymbol] = useState(() => {
    const saved = localStorage.getItem(LAST_SYMBOL_KEY);
    return SYMBOLS.includes(saved) ? saved : SYMBOLS[0];
  });

  const { orderBook, currentPrice, status } = useMarketData(activeSymbol);
  const { trades } = useTrades(activeSymbol);
  const profitLoss = useProfitLoss(currentUser?.id);
  const { stockOwnership, refresh: refreshOwnership } = useStockOwnership(currentUser?.id);
  const activeOrders = useActiveOrders(currentUser?.id);

  const selectSymbol = (symbol) => {
    setActiveSymbol(symbol);
    localStorage.setItem(LAST_SYMBOL_KEY, symbol);
  };

  // After placing or cancelling an order, refresh the cash balance, the shares
  // available to sell and the open orders.
  const handleOrderPlaced = async () => {
    refreshOwnership();
    activeOrders.refresh();
    try {
      const res = await fetch(`${API_URL}/auth/me`, { headers: authHeaders() });
      if (res.ok) {
        const data = await res.json();
        setUser(prev => ({ ...prev, balance: data.user.balance }));
      }
    } catch (err) {
      console.error('Failed to refresh user data:', err);
    }
  };

  return (
    <div className="app app--fill">
      <Header status={status} />
      <main className="page">
        <InstrumentBar
          symbols={SYMBOLS}
          activeSymbol={activeSymbol}
          onSelect={selectSymbol}
          currentPrice={currentPrice}
          orderBook={orderBook}
          trades={trades}
        />

        <div className="trade-grid">
          <ChartPanel symbol={activeSymbol} status={status} />
          <OrderBook orderBook={orderBook} currentPrice={currentPrice} />
          <RecentTrades symbol={activeSymbol} trades={trades} />

          <div className="area-side">
            <OrderForm
              user={currentUser}
              symbol={activeSymbol}
              currentPrice={currentPrice}
              stockOwnership={stockOwnership}
              onLoginClick={() => toggleAuthModal('login')}
              onOrderPlaced={handleOrderPlaced}
            />
            {currentUser ? (
              <>
                <AccountSummary user={currentUser} profitLoss={profitLoss} />
                <Positions stockOwnership={stockOwnership} onSelect={selectSymbol} />
              </>
            ) : (
              <About />
            )}
          </div>

          <OpenOrders
            user={currentUser}
            symbol={activeSymbol}
            orders={activeOrders.orders}
            loading={activeOrders.loading}
            onChanged={handleOrderPlaced}
            onLoginClick={() => toggleAuthModal('login')}
          />
        </div>
      </main>
      <Footer />
    </div>
  );
}

export default TradingPage;
