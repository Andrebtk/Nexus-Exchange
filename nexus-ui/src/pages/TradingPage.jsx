import { useState } from 'react';
import { useAuth } from '../context/useAuth';
import { API_URL, SYMBOLS, authHeaders } from '../config';
import { theme } from '../theme';
import { useMarketData } from '../hooks/useMarketData';
import { useProfitLoss } from '../hooks/useProfitLoss';
import { useStockOwnership } from '../hooks/useStockOwnership';
import { Header } from '../components/trading/Header';
import { SymbolBar } from '../components/trading/SymbolBar';
import { PriceChart } from '../components/trading/PriceChart';
import { PnLCards } from '../components/trading/PnLCards';
import { OrderBook } from '../components/trading/OrderBook';
import { OrderForm } from '../components/trading/OrderForm';

const LAST_SYMBOL_KEY = 'lastVisitedSymbol';

function TradingPage() {
  const { user, logout, toggleAuthModal, setUser, isAuthenticated } = useAuth();
  const currentUser = isAuthenticated ? user : null;

  const [activeSymbol, setActiveSymbol] = useState(() => {
    const saved = localStorage.getItem(LAST_SYMBOL_KEY);
    return SYMBOLS.includes(saved) ? saved : SYMBOLS[0];
  });

  const { orderBook, currentPrice, priceHistory } = useMarketData(activeSymbol);
  const profitLoss = useProfitLoss(currentUser?.id);
  const { stockOwnership, refresh: refreshOwnership } = useStockOwnership(currentUser?.id);

  const selectSymbol = (symbol) => {
    setActiveSymbol(symbol);
    localStorage.setItem(LAST_SYMBOL_KEY, symbol);
  };

  // After an order, refresh the balance in the header and the shares available to sell.
  const handleOrderPlaced = async () => {
    refreshOwnership();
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
    <div style={{ minHeight: '100vh', backgroundColor: theme.bg, color: theme.textMain, padding: '20px', boxSizing: 'border-box' }}>
      <div style={{ maxWidth: '1100px', margin: '0 auto' }}>
        <Header user={currentUser} onLogout={logout} onLoginClick={toggleAuthModal} />
        <SymbolBar symbols={SYMBOLS} activeSymbol={activeSymbol} onSelect={selectSymbol} currentPrice={currentPrice} />
        <PriceChart symbol={activeSymbol} priceHistory={priceHistory} />
        {currentUser && <PnLCards profitLoss={profitLoss} />}

        <div style={{ display: 'flex', gap: '20px', flexWrap: 'wrap' }}>
          <OrderBook orderBook={orderBook} currentPrice={currentPrice} />
          <OrderForm
            user={currentUser}
            symbol={activeSymbol}
            currentPrice={currentPrice}
            stockOwnership={stockOwnership}
            onLoginClick={toggleAuthModal}
            onOrderPlaced={handleOrderPlaced}
          />
        </div>
      </div>
    </div>
  );
}

export default TradingPage;
