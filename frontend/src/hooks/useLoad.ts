import { useCallback, useEffect, useState } from 'react'

interface LoadState<T> {
  data?: T
  error?: unknown
  settledVersion: number
}

/**
 * Loads data with a stable `load` function. `reload()` keeps the previous data visible
 * while the next request is in flight, so tables do not flash empty after every edit.
 */
export function useLoad<T>(load: () => Promise<T>) {
  const [state, setState] = useState<LoadState<T>>({ settledVersion: -1 })
  const [version, setVersion] = useState(0)

  useEffect(() => {
    let alive = true
    load().then(
      (data) => {
        if (alive) setState({ data, settledVersion: version })
      },
      (error: unknown) => {
        if (alive) setState((previous) => ({ ...previous, error, settledVersion: version }))
      },
    )
    return () => {
      alive = false
    }
  }, [load, version])

  const reload = useCallback(() => setVersion((value) => value + 1), [])
  const loading = state.settledVersion !== version
  return { data: state.data, error: loading ? undefined : state.error, loading, reload }
}
