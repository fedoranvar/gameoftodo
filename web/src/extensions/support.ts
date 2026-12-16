import { useSyncExternalStore } from 'react'
import { resettable } from '../lib/moduleState'
import { createSignal } from '../lib/store'

const changes = createSignal()
let supported: boolean | undefined

resettable('extensionSupport', () => { supported = undefined })

export function rememberExtensionSupport(version?: number) {
  const available = version === 1
  if (supported !== available) {
    supported = available
    changes.notify()
  }
}

export function useExtensionSupport() {
  return useSyncExternalStore(changes.subscribe, () => supported, () => undefined)
}
