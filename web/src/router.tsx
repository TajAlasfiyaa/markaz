import { createBrowserRouter } from 'react-router'
import { AdminDevicesPage } from './pages/admin/AdminDevicesPage.tsx'
import { AdminLayout } from './pages/admin/AdminLayout.tsx'
import { AdminTenantPage } from './pages/admin/AdminTenantPage.tsx'
import { AdminTenantsPage } from './pages/admin/AdminTenantsPage.tsx'
import { AppLayout } from './pages/AppLayout.tsx'
import { BotPage } from './pages/BotPage.tsx'
import { ConversationsPage } from './pages/ConversationsPage.tsx'
import { CoursesPage } from './pages/CoursesPage.tsx'
import { DevicesPage } from './pages/DevicesPage.tsx'
import { HomePage } from './pages/HomePage.tsx'
import { LoginPage, SignupPage } from './pages/AuthPages.tsx'
import { NotFoundPage } from './pages/NotFoundPage.tsx'
import { PaymentPage } from './pages/PaymentPage.tsx'
import { RegistrationsPage } from './pages/RegistrationsPage.tsx'

export const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  { path: '/signup', element: <SignupPage /> },
  {
    path: '/',
    element: <AppLayout />,
    children: [
      { index: true, element: <HomePage /> },
      { path: 'devices', element: <DevicesPage /> },
      { path: 'courses', element: <CoursesPage /> },
      { path: 'payment', element: <PaymentPage /> },
      { path: 'registrations', element: <RegistrationsPage /> },
      { path: 'bot', element: <BotPage /> },
      { path: 'conversations', element: <ConversationsPage /> },
    ],
  },
  {
    path: '/admin',
    element: <AdminLayout />,
    children: [
      { index: true, element: <AdminTenantsPage /> },
      { path: 'tenants/:id', element: <AdminTenantPage /> },
      { path: 'devices', element: <AdminDevicesPage /> },
    ],
  },
  { path: '*', element: <NotFoundPage /> },
])
