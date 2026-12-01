import { createContext, useContext, useEffect } from 'react'

export const WorkspaceGestureBlockContext = createContext<(change: number) => void>(() => {})

export function useBlockWorkspaceGestures() {
  const block = useContext(WorkspaceGestureBlockContext)
  useEffect(() => { block(1); return () => block(-1) }, [block])
}
