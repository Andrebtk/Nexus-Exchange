import { theme } from '../../theme';
import { Spinner } from '../Spinner';

function Card({ label, color, loading, children }) {
  return (
    <div style={{ flex: '1 1 300px', border: `1px solid ${color}`, padding: '20px', borderRadius: '8px', backgroundColor: theme.panel }}>
      <div style={{ fontSize: '12px', color: theme.textMuted, textTransform: 'uppercase', letterSpacing: '1px', marginBottom: '10px' }}>
        {label}
      </div>
      <div style={{ fontSize: '28px', fontWeight: 'bold', color }}>
        {loading ? <Spinner size={24} color={color} /> : children}
      </div>
    </div>
  );
}

// Realized profit, loss and net result for the logged-in user.
export function PnLCards({ profitLoss }) {
  const { profit, loss, net, loading } = profitLoss;
  const netColor = net >= 0 ? theme.buy : theme.sell;

  return (
    <div style={{ width: '100%', marginBottom: '20px', display: 'flex', gap: '20px', flexWrap: 'wrap' }}>
      <Card label="Your Profit" color={theme.buy} loading={loading}>${Math.round(profit)}</Card>
      <Card label="Your Loss" color={theme.sell} loading={loading}>${Math.round(Math.abs(loss))}</Card>
      <Card label="Your Net Result" color={netColor} loading={loading}>
        {net >= 0 ? '+' : '-'}${Math.round(Math.abs(net))}
      </Card>
    </div>
  );
}
