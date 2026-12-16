import { useEffect, useState } from 'react'
import { useDateTimeFormat } from '../../app/DateTimePrefsProvider'
import { request } from '../../lib/api'
import { formatNumber, t } from '../../lib/i18n'
import { Button, LinkButton, NumberInput, SettingRow, SettingsSection, TruncatedText } from '../../ui'

const methods = '/api/v1/extensions/gameoftodo/methods'
const profilePath = '/settings/extensions/gameoftodo'
const settingsPath = '/settings/extensions/gameoftodo-settings'

interface Progress {
  xp: number
  level: number
  levelXP: number
  intoLevel: number
  toNextLevel: number
}

interface Player {
  progress: Progress
  workspaces: (Progress & { id: string; name: string })[]
  recent: { id: string; workspaceId: string; xp: number; reason: string; observedAt: number }[]
}

interface Preferences {
  awardXP: number
  levelXP: number
}

function xp(value: number) {
  return t('{xp} XP', { xp: formatNumber(value) })
}

function level(value: number) {
  return t('Level {level}', { level: formatNumber(value) })
}

function Profile({ player }: { player: Player }) {
  const { formatInstant } = useDateTimeFormat()
  const progress = player.progress
  const names = new Map(player.workspaces.map(({ id, name }) => [id, name]))
  return <>
    <SettingsSection title={t('Progress')} keepHeading>
      <SettingRow label={level(progress.level)} status={<output>{xp(progress.xp)}</output>}
        description={<>
          <progress className="my-2 block h-2 w-full appearance-none overflow-hidden rounded-chip bg-raised [&::-webkit-progress-bar]:bg-raised [&::-webkit-progress-value]:bg-accent [&::-moz-progress-bar]:bg-accent" value={progress.intoLevel} max={progress.levelXP}
            aria-label={t('Progress to the next level')} />
          {t('{xp} XP to the next level', { xp: formatNumber(progress.toNextLevel) })}
        </>}
        control={<LinkButton href={settingsPath} variant="secondary">{t('Settings')}</LinkButton>} />
    </SettingsSection>
    <SettingsSection title={t('Workspaces')} keepHeading>
      {player.workspaces.map((workspace) => <SettingRow key={workspace.id} label={<TruncatedText text={workspace.name} className="block max-w-full" />}
        status={level(workspace.level)} control={xp(workspace.xp)} inline />)}
    </SettingsSection>
    <SettingsSection title={t('Recent XP')} keepHeading>
      {player.recent.length === 0 && <p className="py-4 text-meta text-muted">{t('No XP recorded yet')}</p>}
      {player.recent.map((entry) => {
        const observed = new Date(entry.observedAt)
        const reason = entry.reason === 'completed' ? t('Task completed') : entry.reason === 'skipped' ? t('Task skipped') : t('Task reopened')
        return <SettingRow key={entry.id} label={reason}
          description={<><span className="wrap-anywhere">{names.get(entry.workspaceId)}</span> · <time dateTime={observed.toISOString()}>{formatInstant(entry.observedAt, 'date')}</time></>}
          control={<span className="tabular-nums">{entry.xp > 0 ? '+' : ''}{xp(entry.xp)}</span>} inline />
      })}
    </SettingsSection>
  </>
}

function PreferencesForm({ initial }: { initial: Preferences }) {
  const [saved, setSaved] = useState(initial)
  const [awardXP, setAward] = useState(initial.awardXP)
  const [levelXP, setStep] = useState(initial.levelXP)
  const [awardValid, setAwardValid] = useState(true)
  const [stepValid, setStepValid] = useState(true)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState<'saved' | 'error'>()
  const dirty = saved.awardXP !== awardXP || saved.levelXP !== levelXP
  async function save() {
    if (!dirty || !awardValid || !stepValid || busy) return
    setBusy(true)
    setMessage(undefined)
    try {
      setSaved(await request<Preferences>('PUT', `${methods}/preferences`, { awardXP, levelXP }))
      setMessage('saved')
    } catch {
      setMessage('error')
    } finally {
      setBusy(false)
    }
  }
  return <form onSubmit={(event) => { event.preventDefault(); void save() }}>
    <SettingsSection title={t('XP settings')} keepHeading>
      <SettingRow label={t('XP per completed task')} control={
        <NumberInput label={t('XP per completed task')} hideLabel value={awardXP} disabled={busy}
          min={1} max={1000} unit="XP" onChange={(value) => { if (value !== null) setAward(value) }} onValidityChange={setAwardValid} />} />
      <SettingRow label={t('XP per level')} control={
        <NumberInput label={t('XP per level')} hideLabel value={levelXP} disabled={busy}
          min={1} max={100000} unit="XP" onChange={(value) => { if (value !== null) setStep(value) }} onValidityChange={setStepValid} />} />
      <div className="flex flex-wrap items-center gap-3 py-4">
        <Button type="submit" disabled={!dirty || !awardValid || !stepValid || busy}>{t('Save')}</Button>
        <LinkButton href={profilePath} variant="secondary">{t('Profile')}</LinkButton>
        {message === 'saved' && <span role="status">{t('Saved')}</span>}
        {message === 'error' && <span role="alert">{t('Could not save your settings')}</span>}
      </div>
    </SettingsSection>
  </form>
}

function Load<T>({ endpoint, render }: { endpoint: string; render(value: T): React.ReactNode }) {
  const [data, setData] = useState<T>()
  const [error, setError] = useState(false)
  useEffect(() => {
    const controller = new AbortController()
    void request<T>('GET', `${methods}/${endpoint}`, undefined, false, { signal: controller.signal }).then(
      (value) => { if (!controller.signal.aborted) setData(value) },
      () => { if (!controller.signal.aborted) setError(true) },
    )
    return () => controller.abort()
  }, [endpoint])
  if (error) return <p role="alert">{t('Could not load GameOfTodo')}</p>
  return data ? render(data) : <p role="status">{t('Loading…')}</p>
}

export default function GameOfTodo({ settings }: { settings: boolean }) {
  return settings
    ? <Load<Preferences> key="preferences" endpoint="preferences" render={(initial) => <PreferencesForm initial={initial} />} />
    : <Load<Player> key="profile" endpoint="player-get" render={(player) => <Profile player={player} />} />
}
