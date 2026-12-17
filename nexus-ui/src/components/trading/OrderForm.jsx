import { useState } from 'react';
import { API_URL, authHeaders } from '../../config';
import { centsToInput, formatQty, formatUSD, parseCents } from '../../format';

// Quantities are whole shares: drop anything after a decimal point or comma.
function wholeNumber(value) {
  return value.replace(',', '.').split('.')[0];
}

// Prices allow up to two decimals (cents); a comma counts as a decimal point.
function priceInput(value) {
  const [whole, cents] = value.replace(',', '.').split('.');
  return cents === undefined ? whole : `${whole}.${cents.slice(0, 2)}`;
}

// Limit order entry. Calls onOrderPlaced after the API accepts an order.
export function OrderForm({ user, symbol, currentPrice, stockOwnership, onLoginClick, onOrderPlaced }) {
  const [isBuy, setIsBuy] = useState(true);
  const [price, setPrice] = useState('');
  const [quantity, setQuantity] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [message, setMessage] = useState(null); // { type: 'error' | 'success', text }

  const owned = stockOwnership[symbol] ?? 0;
  const priceCents = parseCents(price);
  const total = (priceCents ?? 0) * (parseInt(quantity, 10) || 0); // cents
  const side = isBuy ? 'buy' : 'sell';

  const chooseSide = (buy) => {
    setIsBuy(buy);
    setMessage(null);
  };

  const submitOrder = async (e) => {
    e.preventDefault();
    if (!user) {
      onLoginClick();
      return;
    }

    if (!priceCents) {
      setMessage({ type: 'error', text: 'Enter a price above zero, with at most two decimals.' });
      return;
    }

    const order = {
      symbol,
      isBuy,
      quantity: parseInt(quantity, 10),
      price_cents: priceCents
    };

    setSubmitting(true);
    setMessage(null);
    try {
      const res = await fetch(`${API_URL}/order`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', ...authHeaders() },
        body: JSON.stringify(order)
      });

      if (res.ok) {
        setMessage({
          type: 'success',
          text: `${isBuy ? 'Buy' : 'Sell'} order placed: ${formatQty(order.quantity)} ${symbol} at ${formatUSD(order.price_cents)}.`
        });
        setPrice('');
        setQuantity('');
        onOrderPlaced();
      } else if (res.status === 401) {
        setMessage({ type: 'error', text: 'Your session has expired. Log in again to trade.' });
      } else {
        const data = await res.json().catch(() => ({}));
        setMessage({ type: 'error', text: data.error || 'The order was rejected.' });
      }
    } catch (err) {
      console.error('API error:', err);
      setMessage({ type: 'error', text: 'Could not reach the server. Try again in a moment.' });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section className="panel">
      <div className="panel__head">
        <h2 className="panel__title">Place order</h2>
        <span className="panel__meta">Limit · {symbol}</span>
      </div>

      <form className="panel__body order-form" onSubmit={submitOrder}>
        <div className="segmented" role="group" aria-label="Side">
          <button type="button" className="segmented__btn segmented__btn--buy" aria-pressed={isBuy} onClick={() => chooseSide(true)}>Buy</button>
          <button type="button" className="segmented__btn segmented__btn--sell" aria-pressed={!isBuy} onClick={() => chooseSide(false)}>Sell</button>
        </div>

        <div className="field">
          <div className="field__top">
            <label className="field__label" htmlFor="order-price">Limit price</label>
            {currentPrice > 0 && (
              <button type="button" className="link-btn" onClick={() => setPrice(centsToInput(currentPrice))}>
                Use mid {formatUSD(Math.round(currentPrice))}
              </button>
            )}
          </div>
          <div className="input">
            <input
              id="order-price"
              type="number"
              inputMode="decimal"
              min="0.01"
              step="0.01"
              placeholder="0.00"
              value={price}
              onChange={(e) => setPrice(priceInput(e.target.value))}
              required
            />
            <span className="input__suffix">USD</span>
          </div>
        </div>

        <div className="field">
          <div className="field__top">
            <label className="field__label" htmlFor="order-qty">Quantity</label>
            {!isBuy && user && (
              <button type="button" className="link-btn" onClick={() => setQuantity(String(owned))} disabled={owned === 0}>
                Max {formatQty(owned)}
              </button>
            )}
          </div>
          <div className="input">
            <input
              id="order-qty"
              type="number"
              inputMode="numeric"
              min="1"
              step="1"
              placeholder="0"
              value={quantity}
              onChange={(e) => setQuantity(wholeNumber(e.target.value))}
              required
            />
            <span className="input__suffix">Shares</span>
          </div>
        </div>

        <dl className="summary">
          <div className="summary__row">
            <dt>Order value</dt>
            <dd className="num">{formatUSD(total)}</dd>
          </div>
          <div className="summary__row">
            <dt>{isBuy ? 'Available cash' : `Available ${symbol}`}</dt>
            <dd className="num">
              {user ? (isBuy ? formatUSD(user.balance) : `${formatQty(owned)} shares`) : '—'}
            </dd>
          </div>
        </dl>

        {message && <div className={`alert alert--${message.type}`} role="status">{message.text}</div>}

        {user ? (
          <button type="submit" className={`btn btn--lg btn--block btn--${side}`} disabled={submitting}>
            {submitting ? 'Placing order…' : `${isBuy ? 'Buy' : 'Sell'} ${symbol}`}
          </button>
        ) : (
          <div className="signed-out">
            <span>Create a free account to trade. New accounts start with $1,000 of simulated cash.</span>
            <button type="button" className="btn btn--primary btn--block" onClick={onLoginClick}>Log in or sign up</button>
          </div>
        )}

        <p className="form-note">
          A price that crosses the spread fills right away. Any unfilled quantity rests in the book until it matches or you cancel it.
        </p>
      </form>
    </section>
  );
}
