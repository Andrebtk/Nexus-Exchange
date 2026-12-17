import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { createBrowserRouter, RouterProvider } from 'react-router-dom'
import './index.css'
import TradingPage from './pages/TradingPage'
import ProfilePage from './pages/ProfilePage'
import { AuthProvider } from './context/AuthContext'
import { ColdStartNotice } from './components/ColdStartNotice'

const router = createBrowserRouter([
  {
    path: '/',
    element: <TradingPage />,
  },
  {
    path: '/profile',
    element: <ProfilePage />,
  },
]);

createRoot(document.getElementById('root')).render(
  <StrictMode>
    <AuthProvider>
      <RouterProvider router={router} />
      <ColdStartNotice />
    </AuthProvider>
  </StrictMode>,
)
