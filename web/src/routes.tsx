import { createBrowserRouter } from 'react-router-dom'

import AppShell from './components/AppShell'
import ProtectedLayout from './components/ProtectedLayout'
import CustomersPage from './pages/CustomersPage'
import EmptyChat from './pages/EmptyChat'
import InboxPage from './pages/InboxPage'
import LoginPage from './pages/LoginPage'
import NotFoundPage from './pages/NotFoundPage'
import RemindersPage from './pages/RemindersPage'
import ThreadPage from './pages/ThreadPage'

// The one route table for the whole frontend.
export const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  {
    element: <ProtectedLayout />,
    children: [
      {
        element: <AppShell />,
        children: [
          {
            path: '/',
            element: <InboxPage />,
            children: [
              { index: true, element: <EmptyChat /> },
              { path: 'c/:conversationId', element: <ThreadPage /> },
            ],
          },
          { path: 'customers', element: <CustomersPage /> },
          { path: 'reminders', element: <RemindersPage /> },
        ],
      },
    ],
  },
  { path: '*', element: <NotFoundPage /> },
])
