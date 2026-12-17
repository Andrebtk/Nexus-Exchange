import { useState } from 'react';
import { API_URL, authHeaders } from '../../config';
import { theme, panelStyle } from '../../theme';

const noticeStyle = {
  padding: '12px',
  backgroundColor: theme.bg,
  borderRadius: '6px',
  marginBottom: '15px',
  textAlign: 'center',
  color: theme.textMain
};

function sideButtonStyle(selected, color) {
  return {
    flex: 1, padding: '10px', borderRadius: '4px', cursor: 'pointer', fontWeight: 'bold',
    backgroundColor: selected ? color : theme.bg,
    color: selected ? '#fff' : theme.textMuted,
    border: `1px solid ${selected ? color : theme.border}`
  };
}

// Prices are whole dollars: drop anything after a decimal point or comma.
function wholeDollars(value) {
  return value.replace(',', '.').split('.')[0];
}

// Buy/sell form. Calls onOrderPlaced after the API accepts an order.
export function OrderForm({ user, symbol, currentPrice, stockOwnership, onLoginClick, onOrderPlaced }) {
  const [isBuy, setIsBuy] = useState(true);
  const [price, setPrice] = useState("");
  const [quantity, setQuantity] = useState("");

  const submitOrder = async (e) => {
    e.preventDefault();
    if (!price || !quantity) return;

    if (!user || !localStorage.getItem('token')) {
      alert("Please login to place orders. Trading requires authentication.");
      return;
    }

    const order = {
      symbol,
      isBuy,
      quantity: parseInt(quantity, 10),
      price: Math.round(parseFloat(price))
    };

    try {
      const res = await fetch(`${API_URL}/order`, {
        method: "POST",
        headers: { "Content-Type": "application/json", ...authHeaders() },
        body: JSON.stringify(order)
      });

      if (res.ok) {
        setPrice("");
        setQuantity("");
        onOrderPlaced();
      } else if (res.status === 401) {
        alert("Authentication required. Please login to place orders.");
      } else {
        const errorData = await res.json();
        alert(errorData.error || "Failed to place order.");
      }
    } catch (err) {
      console.error("API error:", err);
      alert("Failed to place order. Please try again.");
    }
  };

  const owned = stockOwnership[symbol] ?? 0;

  return (
    <div style={{ ...panelStyle, flex: '1 1 400px' }}>
      <h3 style={{ marginTop: 0, borderBottom: `1px solid ${theme.border}`, paddingBottom: '15px', fontSize: '16px' }}>Place Order</h3>

      {user ? (
        <div style={{ ...noticeStyle, border: `1px solid ${theme.textMuted}`, fontSize: '12px' }}>
          <strong>💡 Order Execution Tip</strong>
          <div style={{ marginTop: '8px', fontSize: '11px', color: theme.textMuted }}>
            Orders that match immediately with existing orders won't appear in the order book. To place an order that sits in the book, choose a price where no existing orders would match.
          </div>
        </div>
      ) : (
        <div style={{ ...noticeStyle, border: `1px solid ${theme.accent}`, fontSize: '14px' }}>
          <strong>🔒 Demo Mode</strong>
          <div style={{ marginTop: '8px', fontSize: '12px', color: theme.textMuted }}>
            You're in view-only mode. <button onClick={onLoginClick} style={{ background: 'none', border: 'none', color: theme.accent, cursor: 'pointer', fontWeight: '600', padding: '0', textDecoration: 'underline' }}>Login or register</button> to start trading.
          </div>
        </div>
      )}

      <form onSubmit={submitOrder} style={{ display: 'flex', flexDirection: 'column', gap: '20px', marginTop: '20px' }}>
        <div style={{ display: 'flex', gap: '10px' }}>
          <button type="button" onClick={() => setIsBuy(true)} style={sideButtonStyle(isBuy, theme.buy)}>Buy</button>
          <button type="button" onClick={() => setIsBuy(false)} style={sideButtonStyle(!isBuy, theme.sell)}>Sell</button>
        </div>

        <div style={{ display: 'flex', flexDirection: 'column' }}>
          <label style={{ fontSize: '12px', color: theme.textMuted, marginBottom: '5px' }}>Price (USD)</label>
          <div style={{ display: 'flex', alignItems: 'center', backgroundColor: theme.bg, border: `1px solid ${theme.border}`, borderRadius: '4px', padding: '0 10px' }}>
            <span style={{ color: theme.textMuted }}>$</span>
            <input
              type="number"
              step="1"
              value={price}
              onChange={(e) => setPrice(wholeDollars(e.target.value))}
              required
              style={{ flex: 1, padding: '12px 10px', backgroundColor: 'transparent', border: 'none', color: '#fff', outline: 'none', fontSize: '14px' }}
            />
          </div>
          {isBuy && user && (
            <div style={{ marginTop: '8px', fontSize: '12px', color: theme.textMuted }}>
              <span style={{ color: theme.textMain }}>Current price: </span>
              <span style={{ color: theme.buy, fontWeight: 'bold' }}>${Math.round(currentPrice)}</span>
              <button
                type="button"
                onClick={() => setPrice(Math.round(currentPrice).toString())}
                style={{ marginLeft: '8px', padding: '4px 8px', backgroundColor: theme.buy, color: 'white', border: 'none', borderRadius: '4px', cursor: 'pointer', fontSize: '11px', fontWeight: '600' }}
              >
                Use Current Price
              </button>
            </div>
          )}
        </div>

        <div style={{ display: 'flex', flexDirection: 'column' }}>
          <label style={{ fontSize: '12px', color: theme.textMuted, marginBottom: '5px' }}>Amount</label>
          <input
            type="number"
            min="1"
            step="1"
            value={quantity}
            onChange={(e) => setQuantity(e.target.value)}
            required
            style={{ padding: '12px', borderRadius: '4px', border: `1px solid ${theme.border}`, backgroundColor: theme.bg, color: '#fff', outline: 'none', fontSize: '14px' }}
          />
          {!isBuy && user && (
            <div style={{ marginTop: '8px', fontSize: '12px', color: theme.textMuted }}>
              <span style={{ color: theme.textMain }}>You own: </span>
              <span style={{ color: theme.buy, fontWeight: 'bold' }}>{owned}</span>
              <span style={{ color: theme.textMuted }}> shares of {symbol}</span>
            </div>
          )}
        </div>

        <button type="submit" className="submit-button" style={{
          padding: '14px',
          backgroundColor: isBuy ? theme.buy : theme.sell,
          color: 'white',
          border: 'none',
          borderRadius: '4px',
          cursor: 'pointer',
          fontWeight: 'bold',
          fontSize: '16px',
          marginTop: '10px'
        }}>
          {isBuy ? 'Buy' : 'Sell'} {symbol}
        </button>
      </form>
    </div>
  );
}
