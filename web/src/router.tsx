import { createBrowserRouter } from 'react-router'
import { AdminDevicesPage } from './pages/admin/AdminDevicesPage.tsx'
import { AdminLayout } from './pages/admin/AdminLayout.tsx'
import { AdminPaymentsPage } from './pages/admin/AdminPaymentsPage.tsx'
import { AdminPlansPage } from './pages/admin/AdminPlansPage.tsx'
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
import { SchedulePage } from './pages/SchedulePage.tsx'
import { SubscriptionPage } from './pages/SubscriptionPage.tsx'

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
      { path: 'courses/:id/schedule', element: <SchedulePage /> },
      { path: 'payment', element: <PaymentPage /> },
      { path: 'registrations', element: <RegistrationsPage /> },
      { path: 'bot', element: <BotPage /> },
      { path: 'conversations', element: <ConversationsPage /> },
      { path: 'subscription', element: <SubscriptionPage /> },
    ],
  },
  {
    path: '/admin',
    element: <AdminLayout />,
    children: [
      { index: true, element: <AdminTenantsPage /> },
      { path: 'tenants/:id', element: <AdminTenantPage /> },
      { path: 'devices', element: <AdminDevicesPage /> },
      { path: 'payments', element: <AdminPaymentsPage /> },
      { path: 'plans', element: <AdminPlansPage /> },
    ],
  },
  { path: '*', element: <NotFoundPage /> },
])
