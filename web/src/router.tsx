import { createBrowserRouter } from 'react-router'
import { AppLayout } from './pages/AppLayout.tsx'
import { DevicesPage } from './pages/DevicesPage.tsx'
import { HomePage } from './pages/HomePage.tsx'
import { LoginPage, SignupPage } from './pages/AuthPages.tsx'
import { NotFoundPage } from './pages/NotFoundPage.tsx'

export const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  { path: '/signup', element: <SignupPage /> },
  {
    path: '/',
    element: <AppLayout />,
    children: [
      { index: true, element: <HomePage /> },
      { path: 'devices', element: <DevicesPage /> },
    ],
  },
  { path: '*', element: <NotFoundPage /> },
])
