import { useCallback, useState } from 'react'

export function useAsyncAction<TArgs extends unknown[], TResult>(action: (...args: TArgs) => Promise<TResult>) {
  const [pending, setPending] = useState(false)
  const execute = useCallback(async (...args: TArgs) => {
    setPending(true)
    try { return await action(...args) } finally { setPending(false) }
  }, [action])
  return { execute, pending }
}
