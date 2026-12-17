import { useNavigate } from 'react-router-dom';
import { theme } from '../../theme';

const buttonStyle = {
  padding: '8px 16px', color: 'white',
  border: 'none', borderRadius: '6px', cursor: 'pointer',
  fontSize: '14px', fontWeight: '600'
};

// Page title plus the user's avatar, balance and account buttons.
export function Header({ user, onLogout, onLoginClick }) {
  const navigate = useNavigate();

  return (
    <header style={{ marginBottom: '20px', display: 'flex', justifyContent: 'space-between', alignItems: 'center' }}>
      <h1 style={{ margin: 0, fontSize: '32px', fontWeight: '800', letterSpacing: '-0.5px' }}>Nexus Exchange</h1>

      <div style={{ display: 'flex', gap: '12px', alignItems: 'center' }}>
        {user ? (
          <>
            <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
              <div style={{
                width: '32px', height: '32px', backgroundColor: theme.accent,
                borderRadius: '50%', display: 'flex', alignItems: 'center',
                justifyContent: 'center', color: 'white', fontWeight: 'bold'
              }}>
                {user.username.charAt(0).toUpperCase()}
              </div>
              <span style={{ color: theme.textMain, fontWeight: '500' }}>{user.username}</span>
            </div>
            <div style={{
              backgroundColor: theme.panel, padding: '8px 16px', borderRadius: '6px',
              border: `1px solid ${theme.border}`, fontSize: '14px'
            }}>
              <span style={{ color: theme.textMuted, fontSize: '12px' }}>Balance: </span>
              <span style={{ color: theme.textMain, fontWeight: '600' }}>${user.balance?.toFixed(2) || '0.00'}</span>
            </div>
            <button onClick={() => navigate('/profile')} style={{ ...buttonStyle, backgroundColor: theme.accent }}>
              👤 Profile
            </button>
            <button onClick={onLogout} style={{ ...buttonStyle, backgroundColor: theme.sell }}>
              Logout
            </button>
          </>
        ) : (
          <button onClick={onLoginClick} style={{ ...buttonStyle, backgroundColor: theme.buy }}>
            Login / Register
          </button>
        )}
      </div>
    </header>
  );
}
