// Backend base URL. Set VITE_API_URL in nexus-ui/.env for local development.
export const API_URL = import.meta.env.VITE_API_URL || "https://nexus-backend-bncw.onrender.com";

export const SYMBOLS = ["AAPL", "MSFT", "NVDA", "TSLA"];

// Authorization header for the logged-in user, or no header when logged out.
export function authHeaders() {
  const token = localStorage.getItem('token');
  return token ? { Authorization: `Bearer ${token}` } : {};
}
