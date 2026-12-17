import { useState, useEffect } from 'react';
import { Auth } from '../components/Auth';
import { API_URL } from '../config';
import { AuthContext } from './useAuth';

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null);
  const [loading, setLoading] = useState(true);
  // null when closed, otherwise 'login' or 'register'.
  const [authMode, setAuthMode] = useState(null);
  const showAuthModal = authMode !== null;
  const [isAuthenticated, setIsAuthenticated] = useState(false);

  // Check for existing session on app load
  useEffect(() => {
    const checkAuth = async () => {
      const token = localStorage.getItem('token');
      if (!token) {
        // No existing session, set user to null (no guest creation)
        setUser(null);
        setIsAuthenticated(false);
        setLoading(false);
        return;
      }

      try {
        const response = await fetch(`${API_URL}/auth/me`, {
          headers: {
            'Authorization': `Bearer ${token}`
          }
        });

        if (response.ok) {
          const data = await response.json();
          setUser(data.user);
          setIsAuthenticated(true);
        } else {
          // Token is invalid, clear it
          localStorage.removeItem('token');
          localStorage.removeItem('user');
          setUser(null);
          setIsAuthenticated(false);
        }
      } catch (error) {
        console.error('Failed to check auth:', error);
        setUser(null);
        setIsAuthenticated(false);
      } finally {
        setLoading(false);
      }
    };

    checkAuth();
  }, []);

  const login = (userData) => {
    setUser(userData);
    setIsAuthenticated(true);
    setAuthMode(null);
  };

  const logout = () => {
    localStorage.removeItem('token');
    localStorage.removeItem('user');
    setUser(null);
    setIsAuthenticated(false);
  };

  // Opens the sign-in dialog ('login' or 'register'), or closes it when open.
  const toggleAuthModal = (mode = 'login') => {
    setAuthMode(prev => (prev ? null : (typeof mode === 'string' ? mode : 'login')));
  };

      return (
        <AuthContext.Provider value={{
          user,
          loading,
          showAuthModal,
          isAuthenticated,
          setUser,
          login,
          logout,
          toggleAuthModal
        }}>
          {children}
          {showAuthModal && (
            <Auth initialMode={authMode} onLoginSuccess={login} onClose={() => setAuthMode(null)} />
          )}
        </AuthContext.Provider>
      );
}
