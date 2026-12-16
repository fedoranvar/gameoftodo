import assert from 'node:assert/strict'
import { mkdtemp, mkdir, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { launch, loadPlaywright, startServer } from './lib/harness.mjs'

const reference = process.env.OPENTODO_REFERENCE_BIN
assert(reference, 'Set OPENTODO_REFERENCE_BIN to a server built at the pinned OpenTodo baseline')
const pw = await loadPlaywright()
const browser = await launch(pw)
const dataDir = await mkdtemp(join(tmpdir(), 'gameoftodo-compat-'))
const email = 'extensions@example.com'
const password = 'extension test password'
const taskTitle = 'Original OpenTodo task'
const gamePath = '/api/v1/extensions/gameoftodo'
const gameProfile = '/settings/extensions/gameoftodo'
let original, fork

async function request(context, base, method, path, data, status) {
  const response = await context.request.fetch(base + path, { method, data })
  assert.equal(response.status(), status, `${method} ${path}: ${await response.text()}`)
  return status === 204 ? undefined : response.json()
}

async function client(server, assets, register = false) {
  const ctx = await browser.newContext({ viewport: { width: 1280, height: 800 }, serviceWorkers: 'block' })
  // Both PWAs are same-origin clients. In a mixed pair only static assets come
  // from the other binary; cookies and API traffic stay on the selected server.
  if (assets.base !== server.base) {
    await ctx.route(`${server.base}/**`, async (route) => {
      const url = new URL(route.request().url())
      if (url.pathname.startsWith('/api/') || url.pathname === '/mcp') {
        return route.continue()
      }
      const response = await route.fetch({ url: new URL(url.pathname + url.search, assets.base).href })
      await route.fulfill({ response })
    })
  }
  await request(ctx, server.base, 'POST', register ? '/api/v1/auth/register' : '/api/v1/auth/login',
    register ? { email, password, name: 'Extension Tester' } : { email, password }, register ? 201 : 200)
  return ctx
}

async function inbox(page, server) {
  await page.goto(server.base + '/inbox')
  const welcome = page.locator('[data-welcome-close]')
  if (await welcome.isVisible()) await welcome.click()
  await page.getByRole('combobox', { name: 'Add a task' }).waitFor()
  await page.getByRole('button', { name: new RegExp('^' + taskTitle) }).waitFor()
}

async function settings(page, server, available, probes = false) {
  const probe = probes ? page.waitForResponse((response) =>
    new URL(response.url()).pathname === '/api/v1/auth/status') : undefined
  await page.goto(server.base + '/settings')
  await page.getByRole('heading', { name: 'Settings', exact: true }).waitFor()
  if (probe) assert.equal((await (await probe).json()).extensionContractVersion, available ? 1 : undefined)
  const link = page.getByRole('link', { name: /^Extensions/ }).first()
  await link.waitFor({ state: available ? 'visible' : 'hidden' })
  return link
}

try {
  original = await startServer({ bin: reference, dataDir, output: 'on-failure' })
  const before = await client(original, original, true)
  const originalTask = await request(before, original.base, 'POST', '/api/v1/tasks', { title: taskTitle }, 201)
  await inbox(await before.newPage(), original)
  await before.close()
  console.log('OpenTodo PWA → OpenTodo server')

  fork = await startServer({ output: 'on-failure' })
  const mixed = await client(original, fork)
  const mixedPage = await mixed.newPage()
  await inbox(mixedPage, original)
  await settings(mixedPage, original, false, true)
  assert.equal((await mixed.request.get(original.base + '/api/v1/extensions')).status(), 404)
  await mixed.close()
  console.log('GameOfTodo PWA → OpenTodo server (base mode)')

  // Keep the clean reference process for its static assets after upgrading a copy.
  await original.stop()
  const referenceAssets = await startServer({ bin: reference, output: 'on-failure' })
  try {
    await fork.stop()
    fork = await startServer({ dataDir, output: 'on-failure' })
    const older = await client(fork, referenceAssets)
    const olderPage = await older.newPage()
    await inbox(olderPage, fork)
    await settings(olderPage, fork, false)
    const after = await request(older, fork.base, 'GET', `/api/v1/tasks/${originalTask.id}`, undefined, 200)
    assert.equal(after.title, taskTitle)
    await request(older, fork.base, 'PUT', gamePath + '/state', { enabled: true }, 200)
    await olderPage.reload()
    await olderPage.getByRole('heading', { name: 'Settings', exact: true }).waitFor()
    await settings(olderPage, fork, false)
    const mixedTask = await request(older, fork.base, 'POST', '/api/v1/tasks', { title: 'Mixed client completion' }, 201)
    await request(older, fork.base, 'PATCH', `/api/v1/tasks/${mixedTask.id}`, { completed_at: Date.now() }, 200)
    assert.equal((await request(older, fork.base, 'GET', gamePath + '/methods/player-get', undefined, 200)).progress.xp, 10)
    await request(older, fork.base, 'PATCH', `/api/v1/tasks/${mixedTask.id}`, { completed_at: null }, 200)
    await request(older, fork.base, 'PUT', gamePath + '/state', { enabled: false }, 200)
    await older.close()
    console.log('OpenTodo PWA → GameOfTodo server, original task preserved after upgrade')

    const modified = await client(fork, fork)
    const page = await modified.newPage()
    await inbox(page, fork)
    await (await settings(page, fork, true, true)).click()
    const pluginHeading = page.getByRole('heading', { name: 'Demo Plugin', exact: true })
    await pluginHeading.waitFor()
    assert(!/sr-only/.test(await pluginHeading.getAttribute('class') ?? ''))
    await page.getByText('Counts task completions recorded while this extension is enabled.', { exact: true }).waitFor()
    const toggle = page.getByRole('switch', { name: 'Enable Demo Plugin' })
    assert.equal(await toggle.getAttribute('aria-checked'), 'false')
    await toggle.click()
    const open = page.getByRole('link', { name: 'Open', exact: true })
    await open.waitFor()
    await request(modified, fork.base, 'PATCH', `/api/v1/tasks/${originalTask.id}`, { completed_at: Date.now() }, 200)
    await open.click()
    await page.getByText('Recorded completions', { exact: true }).waitFor()
    assert.equal(await page.locator('output').textContent(), '1')
    await page.getByRole('link', { name: 'Settings', exact: true }).last().click()
    const counting = page.getByRole('switch', { name: 'Count new completions' })
    await counting.click()
    await page.locator('[role="switch"][aria-checked="false"]').waitFor()
    await page.goto(fork.base + '/settings/extensions')
    await toggle.click()
    await open.waitFor({ state: 'hidden' })
    assert.equal((await modified.request.get(fork.base + '/api/v1/extensions/demo/methods/stats')).status(), 404)
    await toggle.click()
    await open.waitFor()
    const stats = await request(modified, fork.base, 'GET', '/api/v1/extensions/demo/methods/stats', undefined, 200)
    assert.deepEqual(stats, { completed: 1, counting: false })
    const shots = process.env.EXTENSION_SHOTS
    for (const width of [1280, 390]) {
      await page.setViewportSize({ width, height: 800 })
      for (const colorScheme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme })
        await toggle.waitFor()
        const size = await page.evaluate(() => ({ inner: innerWidth, actual: document.documentElement.scrollWidth }))
        assert(size.actual <= size.inner, `Extensions overflows at ${width}: ${size.actual}`)
        if (shots) {
          await mkdir(shots, { recursive: true })
          await page.screenshot({ path: join(shots, `extensions-${width}-${colorScheme}.png`) })
        }
      }
    }
    await page.goto(fork.base + '/settings/extensions')
    const gameToggle = page.getByRole('switch', { name: 'Enable GameOfTodo', exact: true })
    await gameToggle.waitFor()
    assert.equal(await gameToggle.getAttribute('aria-checked'), 'false')
    await gameToggle.click()
    const game = page.getByRole('region', { name: 'GameOfTodo', exact: true })
    await game.getByRole('link', { name: 'Open', exact: true }).click()
    await page.getByRole('progressbar', { name: 'Progress to the next level' }).waitFor()
    assert.equal(await page.locator('output').textContent(), '0 XP')
    await page.getByRole('link', { name: 'Settings', exact: true }).last().click()
    await page.getByRole('textbox', { name: 'XP per completed task', exact: true }).fill('15')
    await page.getByRole('textbox', { name: 'XP per level', exact: true }).fill('25')
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await page.getByText('Saved', { exact: true }).waitFor()
    await request(modified, fork.base, 'PATCH', `/api/v1/tasks/${originalTask.id}`, { completed_at: null }, 200)
    await request(modified, fork.base, 'PATCH', `/api/v1/tasks/${originalTask.id}`, { completed_at: Date.now() }, 200)
    await page.getByRole('link', { name: 'Profile', exact: true }).click()
    await page.getByText('10 XP to the next level').waitFor()
    assert.equal(await page.locator('output').textContent(), '15 XP')
    for (const width of [1280, 390]) {
      await page.setViewportSize({ width, height: 800 })
      for (const colorScheme of ['light', 'dark']) {
        await page.emulateMedia({ colorScheme })
        assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
        if (shots) await page.screenshot({ path: join(shots, `gameoftodo-${width}-${colorScheme}.png`) })
      }
    }
    await request(modified, fork.base, 'PATCH', `/api/v1/tasks/${originalTask.id}`, { completed_at: null }, 200)
    await page.reload()
    await page.getByText('−15 XP', { exact: true }).or(page.getByText('-15 XP', { exact: true })).first().waitFor()
    assert.equal(await page.locator('output').textContent(), '0 XP')
    await page.goto(fork.base + '/settings/extensions')
    await gameToggle.click()
    await game.getByRole('link', { name: 'Open', exact: true }).waitFor({ state: 'hidden' })
    await page.goto(fork.base + gameProfile)
    await gameToggle.waitFor()
    assert.equal(await page.getByRole('progressbar', { name: 'Progress to the next level' }).count(), 0)
    await modified.close()
    console.log('GameOfTodo PWA → GameOfTodo server, both plugins exercised with persisted settings')
  } finally {
    await referenceAssets.stop()
  }
} finally {
  await browser.close()
  await fork?.stop()
  await original?.stop()
  await rm(dataDir, { recursive: true, force: true })
}
