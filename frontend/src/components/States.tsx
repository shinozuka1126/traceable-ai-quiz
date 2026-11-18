import type { ReactNode } from 'react'

export function Loading({ label = '正在加载…' }: { label?: string }) {
  return <p className="state" role="status"><span className="dot pending" />{label}</p>
}

export function Failure({ message, requestID, onRetry }: { message: string; requestID?: string; onRetry?: () => void }) {
  return (
    <div className="state error" role="alert">
      <span className="dot failed" />
      <span>{message}{requestID ? `（请求号 ${requestID}）` : ''}</span>
      {onRetry && <button type="button" onClick={onRetry}>重试</button>}
    </div>
  )
}

export function Empty({ children }: { children: ReactNode }) {
  return <p className="state empty">{children}</p>
}
