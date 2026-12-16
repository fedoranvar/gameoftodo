import { Suspense, type ComponentType } from 'react'
import { lazy } from '../lib/lazy'
import { t } from '../lib/i18n'
import type { Task } from '../lib/types'
import { LinkButton, MenuItem } from '../ui'
import { navigate } from '../app/router'
import { Demo } from './demo/Demo'
import { useExtensions, type PluginStatus } from './discovery'

const GameOfTodo = lazy(() => import('./gameoftodo/GameOfTodo'))

function GamePage({ settings }: { settings: boolean }) {
  return <Suspense fallback={<p role="status">{t('Loading…')}</p>}><GameOfTodo settings={settings} /></Suspense>
}

interface WebPlugin {
  id: string
  page: string
  settings: string
  render: ComponentType<{ settings: boolean }>
  taskAction?: { label: string; run: (task: Task) => void }
  taskCard?: ComponentType<{ task: Task }>
}

function DemoTaskCard() {
  return <LinkButton href="/settings/extensions/demo" variant="secondary">Demo Plugin</LinkButton>
}

const plugins: readonly WebPlugin[] = [{
  id: 'demo', page: 'demo', settings: 'demo-settings', render: Demo,
  taskAction: {
    label: 'Open Demo Plugin',
    run: () => navigate({ view: 'settings', section: 'extensions', page: 'demo' }),
  },
  taskCard: DemoTaskCard,
}, {
  id: 'gameoftodo', page: 'gameoftodo', settings: 'gameoftodo-settings', render: GamePage,
}]

export function webPlugin(id: string) {
  return plugins.find((plugin) => plugin.id === id)
}

export function enabledPage(page: string | undefined, statuses: PluginStatus[] | undefined) {
  return plugins.find((plugin) =>
    (plugin.page === page || plugin.settings === page) &&
    statuses?.some((status) => status.id === plugin.id && status.state === 'enabled'))
}

export function ExtensionTaskActions({ task, userId }: { task: Task; userId?: string }) {
  const capabilities = useExtensions(userId)
  return plugins.map(({ id, taskAction }) =>
    taskAction && capabilities?.extensions.some((plugin) => plugin.id === id && plugin.state === 'enabled')
      ? <MenuItem key={id} label={taskAction.label} icon="external-link" onSelect={() => taskAction.run(task)} /> : null)
}

export function ExtensionTaskCards({ task, userId }: { task: Task; userId?: string }) {
  const capabilities = useExtensions(userId)
  return plugins.map(({ id, taskCard: Card }) =>
    Card && capabilities?.extensions.some((plugin) => plugin.id === id && plugin.state === 'enabled')
      ? <Card key={id} task={task} /> : null)
}
