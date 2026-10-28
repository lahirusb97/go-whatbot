// Single source of truth for every backend path.
const API = '/api/v1'

export const endpoints = {
  ping: `${API}/ping`,
  auth: {
    login: `${API}/auth/login`,
    logout: `${API}/auth/logout`,
    me: `${API}/auth/me`,
  },
  conversations: {
    list: `${API}/conversations`,
    unreadByProduct: `${API}/conversations/unread-by-product`,
    thread: (id: string | number) => `${API}/conversations/${id}`,
    read: (id: string | number) => `${API}/conversations/${id}/read`,
    calls: (id: string | number) => `${API}/conversations/${id}/calls`,
    reminders: (id: string | number) => `${API}/conversations/${id}/reminders`,
    ai: (id: string | number) => `${API}/conversations/${id}/ai`,
    registerOptions: `${API}/conversations/register-options`,
    sendCredentials: (id: string | number) => `${API}/conversations/${id}/send-credentials`,
    register: (id: string | number) => `${API}/conversations/${id}/register`,
  },
  reminders: {
    list: `${API}/reminders`,
    done: (id: string | number) => `${API}/reminders/${id}/done`,
    remove: (id: string | number) => `${API}/reminders/${id}`,
  },
  messages: `${API}/messages`,
  messageMedia: (id: string | number) => `${API}/messages/${id}/media`,
  templates: `${API}/templates`,
  events: `${API}/events`,
  suggestions: {
    list: `${API}/suggestions`,
    send: (id: string | number) => `${API}/suggestions/${id}/send`,
    dismiss: (id: string | number) => `${API}/suggestions/${id}/dismiss`,
  },
  knowledge: `${API}/knowledge`,
}
