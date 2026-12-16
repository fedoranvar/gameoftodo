import { useState } from 'react'
import { LinkButton, SettingRow, SettingsSection, Switch } from '../ui'
import { request } from '../lib/api'
import { refreshExtensions, type PluginStatus } from './discovery'
import { enabledPage, webPlugin } from './contributions'

export function ExtensionManager({ statuses, page, userId, owner }: {
  statuses: PluginStatus[]; page?: string; userId: string; owner: boolean
}) {
  const [busy, setBusy] = useState<string>()
  const [error, setError] = useState('')
  const opened = enabledPage(page, statuses)
  if (opened) return <opened.render key={userId} settings={page === opened.settings} />
  async function toggle(id: string, enabled: boolean) {
    setBusy(id)
    setError('')
    try {
      await request<{ enabled: boolean }>('PUT', `/api/v1/extensions/${id}/state`, { enabled })
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : 'Could not change extension state')
    } finally {
      await refreshExtensions(userId)
      setBusy(undefined)
    }
  }
  return <>
    {error && <p role="alert">{error}</p>}
    {statuses.length === 0 && <p>No registered extensions</p>}
    {statuses.map((status) => {
      const plugin = webPlugin(status.id)
      return <SettingsSection key={status.id} title={status.name} description={status.description} keepHeading>
        <SettingRow label="Version" status={status.version} />
        <SettingRow label="Compatibility" status={`${status.compatible ? 'Compatible' : 'Unavailable'} · OpenTodo ${status.appMajor}.x · SDK ${status.sdkMajor}.x`} />
        <SettingRow label="State" status={status.state === 'enabled' ? 'Enabled' : status.state === 'disabled' ? 'Disabled' : 'Unavailable'}
          control={owner && status.compatible ? <Switch label={`Enable ${status.name}`} hideLabel checked={status.state === 'enabled'}
            disabled={busy !== undefined} onChange={(on) => void toggle(status.id, on)} /> : undefined} />
        {status.error && <p role="alert">{status.error}</p>}
        {status.state === 'enabled' && plugin && <div className="flex flex-wrap gap-2 py-3">
          <LinkButton href={`/settings/extensions/${plugin.page}`} variant="secondary">Open</LinkButton>
          <LinkButton href={`/settings/extensions/${plugin.settings}`} variant="secondary">Settings</LinkButton>
        </div>}
      </SettingsSection>
    })}
  </>
}
