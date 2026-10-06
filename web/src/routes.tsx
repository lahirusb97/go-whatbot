import { createBrowserRouter } from 'react-router-dom'

import ProtectedLayout from './components/ProtectedLayout'
import EmptyChat from './pages/EmptyChat'
import InboxPage from './pages/InboxPage'
import LoginPage from './pages/LoginPage'
import NotFoundPage from './pages/NotFoundPage'
import ThreadPage from './pages/ThreadPage'

// The one route table for the whole frontend.
export const router = createBrowserRouter([
  { path: '/login', element: <LoginPage /> },
  {
    element: <ProtectedLayout />,
    children: [
      {
        path: '/',
        element: <InboxPage />,
        children: [
          { index: true, element: <EmptyChat /> },
          { path: 'c/:conversationId', element: <ThreadPage /> },
        ],
      },
    ],
  },
  { path: '*', element: <NotFoundPage /> },
])
