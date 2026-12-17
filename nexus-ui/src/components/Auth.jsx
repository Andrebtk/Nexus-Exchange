import { useState } from 'react';
import { API_URL } from '../config';
import { Modal } from './Modal';

const EMPTY = { username: '', email: '', password: '' };

// Log in / sign up dialog.
export function Auth({ initialMode = 'login', onLoginSuccess, onClose = () => {} }) {
  const [isLogin, setIsLogin] = useState(initialMode !== 'register');
  const [formData, setFormData] = useState(EMPTY);
  const [error, setError] = useState(null);
  const [loading, setLoading] = useState(false);

  const handleChange = (e) => {
    const { name, value } = e.target;
    setFormData(prev => ({ ...prev, [name]: value }));
  };

  const switchMode = () => {
    setIsLogin(!isLogin);
    setError(null);
    setFormData(EMPTY);
  };

  const handleSubmit = async (e) => {
    e.preventDefault();
    setError(null);
    setLoading(true);

    try {
      const endpoint = isLogin ? '/auth/login' : '/auth/register';
      const payload = isLogin
        ? { email: formData.email, password: formData.password }
        : { username: formData.username, email: formData.email, password: formData.password };

      const response = await fetch(`${API_URL}${endpoint}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const data = await response.json().catch(() => ({}));

      if (!response.ok) {
        throw new Error(data.error || 'Authentication failed');
      }

      localStorage.setItem('token', data.token);
      localStorage.setItem('user', JSON.stringify(data.user));
      onLoginSuccess(data.user);
    } catch (err) {
      setError(err.message === 'Failed to fetch' ? 'Could not reach the server. It may still be starting up.' : err.message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      title={isLogin ? 'Log in to Nexus' : 'Create your account'}
      subtitle={isLogin ? 'Trade on the simulated market.' : 'New accounts start with $1,000 of simulated cash.'}
      onClose={onClose}
      labelledBy="auth-title"
    >
      <form className="auth-form" onSubmit={handleSubmit}>
        {error && <div className="alert alert--error" role="alert">{error}</div>}

        {!isLogin && (
          <div className="field">
            <label className="field__label" htmlFor="auth-username">Username</label>
            <div className="input">
              <input id="auth-username" name="username" autoComplete="username" value={formData.username} onChange={handleChange} required />
            </div>
          </div>
        )}

        <div className="field">
          <label className="field__label" htmlFor="auth-email">Email</label>
          <div className="input">
            <input id="auth-email" type="email" name="email" autoComplete="email" value={formData.email} onChange={handleChange} required />
          </div>
        </div>

        <div className="field">
          <label className="field__label" htmlFor="auth-password">Password</label>
          <div className="input">
            <input
              id="auth-password"
              type="password"
              name="password"
              autoComplete={isLogin ? 'current-password' : 'new-password'}
              value={formData.password}
              onChange={handleChange}
              required
              minLength={8}
            />
          </div>
          {!isLogin && <span className="panel__meta">At least 8 characters.</span>}
        </div>

        <button type="submit" className="btn btn--primary btn--lg btn--block" disabled={loading}>
          {loading ? 'Please wait…' : isLogin ? 'Log in' : 'Create account'}
        </button>
      </form>

      <div className="auth-switch">
        {isLogin ? "Don't have an account? " : 'Already have an account? '}
        <button type="button" className="link-btn" onClick={switchMode}>
          {isLogin ? 'Sign up' : 'Log in'}
        </button>
      </div>
    </Modal>
  );
}
