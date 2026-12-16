import { useEffect, useSyncExternalStore } from 'react'
import { request } from '../lib/api'
import { resettable } from '../lib/moduleState'
import { useOnline } from '../lib/online'
import { useExtensionSupport } from './support'

export interface PluginStatus {
  id: string
  name: string
  description: string
  version: string
  author: string
  appMajor: number
  sdkMajor: number
  compatible: boolean
  state: 'disabled' | 'enabled' | 'unavailable'
  error?: string
}

interface Capabilities {
  contractVersion: number
  capabilities: string[]
  extensions: PluginStatus[]
}

type Discovery = Capabilities | null | undefined
const catalogs = new Map<string, Discovery>()
const pending = new Map<string, Promise<void>>()
const subscriptions = new Set<() => void>()

resettable('extensionDiscovery', () => { catalogs.clear(); pending.clear() })

function subscribe(listener: () => void) {
  subscriptions.add(listener)
  return () => { subscriptions.delete(listener) }
}

export function refreshExtensions(userId: string): Promise<void> {
  const active = pending.get(userId)
  if (active) return active
  const load = request<Capabilities>('GET', '/api/v1/extensions')
    .then((response) =>
      response?.contractVersion === 1 && response.capabilities?.includes('web-settings') && Array.isArray(response.extensions)
        ? response : null,
    () => null)
    .then((discovery) => {
      if (pending.get(userId) !== load) return
      catalogs.set(userId, discovery)
      for (const listener of subscriptions) listener()
    })
    .finally(() => { if (pending.get(userId) === load) pending.delete(userId) })
  pending.set(userId, load)
  return load
}

export function useExtensions(userId?: string, refresh = false): Discovery {
  const supported = useExtensionSupport()
  const online = useOnline()
  const catalog = useSyncExternalStore(subscribe, () => userId ? catalogs.get(userId) : null, () => undefined)
  useEffect(() => {
    if (supported && userId && online && (refresh || !catalogs.has(userId))) void refreshExtensions(userId)
  }, [userId, online, refresh, supported])
  return supported !== false && online ? catalog : null
}
