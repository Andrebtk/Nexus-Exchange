import { createContext, useContext } from 'react';

// Shared by AuthProvider (which fills it) and the useAuth hook (which reads it).
export const AuthContext = createContext(null);

export function useAuth() {
  return useContext(AuthContext);
}
