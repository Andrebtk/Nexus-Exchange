import { Link, NavLink, useNavigate } from 'react-router-dom';
import { useAuth } from '../../context/useAuth';
import { formatUSD } from '../../format';
import { Logo } from '../Logo';

const STATUS_TEXT = { live: 'Live', waiting: 'Connecting', offline: 'Offline' };

// Top navigation bar shared by every page. `status` is the market-data
// connection state, shown on the trading page only.
export function Header({ status }) {
  const { user, isAuthenticated, logout, toggleAuthModal } = useAuth();
  const navigate = useNavigate();
  const signedIn = isAuthenticated && user;

  return (
    <header className="topbar">
      <div className="topbar__inner">
        <Link to="/" className="brand">
          <Logo />
          Nexus
          <span className="brand__tag">Simulated</span>
        </Link>

        <nav className="nav">
          <NavLink to="/" end className="nav__link">Trade</NavLink>
          {signedIn && <NavLink to="/profile" className="nav__link">Portfolio</NavLink>}
          <NavLink to="/leaderboard" className="nav__link">Leaderboard</NavLink>
        </nav>

        <div className="topbar__right">
          {status && (
            <div className={`status status--${status}`} title="Market data connection">
              <span className="status__dot" />
              <span className="status__text">{STATUS_TEXT[status]}</span>
            </div>
          )}

          {signedIn ? (
            <>
              <div className="divider-v" />
              <div className="account-chip account-chip--balance">
                <span className="account-chip__label">Cash balance</span>
                <span className="account-chip__value num">{formatUSD(user.balance)}</span>
              </div>
              <div className="account-chip topbar__user">
                <span className="account-chip__label">Signed in as</span>
                <span className="account-chip__value">{user.username}</span>
              </div>
              <button className="btn btn--sm" onClick={() => { logout(); navigate('/'); }}>Log out</button>
            </>
          ) : (
            <>
              <button className="btn btn--ghost btn--sm" onClick={() => toggleAuthModal('login')}>Log in</button>
              <button className="btn btn--primary btn--sm" onClick={() => toggleAuthModal('register')}>Sign up</button>
            </>
          )}
        </div>
      </div>
    </header>
  );
}
