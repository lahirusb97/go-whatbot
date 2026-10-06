import { Link } from 'react-router-dom'

export default function NotFoundPage() {
  return (
    <div className="grid min-h-dvh place-items-center">
      <div className="text-center">
        <h2 className="mb-2 text-xl font-semibold">Page not found</h2>
        <Link to="/" className="text-primary underline">
          Back to chats
        </Link>
      </div>
    </div>
  )
}
