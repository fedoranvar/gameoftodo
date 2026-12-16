import { useEffect, useState } from 'react'
import { request } from '../../lib/api'
import { LinkButton, SettingRow, SettingsSection, Switch } from '../../ui'

interface Stats { completed: number; counting: boolean }

export function Demo({ settings }: { settings: boolean }) {
  const [stats, setStats] = useState<Stats>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    const controller = new AbortController()
    void request<Stats>('GET', '/api/v1/extensions/demo/methods/stats', undefined, false, { signal: controller.signal })
      .then(setStats, () => { if (!controller.signal.aborted) setError('Could not load Demo Plugin') })
    return () => controller.abort()
  }, [])
  async function save(counting: boolean) {
    setBusy(true)
    setError('')
    try {
      setStats(await request<Stats>('PUT', '/api/v1/extensions/demo/methods/preferences', { counting }))
    } catch {
      setError('Could not save your preference')
    } finally {
      setBusy(false)
    }
  }
  return <SettingsSection title={settings ? 'Counting' : 'Task completions'}>
    {error && <p role="alert">{error}</p>}
    {!stats && !error && <p role="status">Loading…</p>}
    {stats && (settings
      ? <SettingRow label="Count new completions" control={<Switch label="Count new completions" hideLabel
        disabled={busy} checked={stats.counting} onChange={(on) => void save(on)} />} />
      : <SettingRow label="Recorded completions" status={<output>{stats.completed}</output>}
        control={<LinkButton href="/settings/extensions/demo-settings" variant="secondary">Settings</LinkButton>} />)}
  </SettingsSection>
}
