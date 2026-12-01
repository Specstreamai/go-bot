const assert = require('node:assert/strict')
const fs = require('node:fs/promises')
const path = require('node:path')
module.exports = async function ({ page, app, native, root }) {
  const base = process.env.SPACES_BACKEND + '/v1/spaces/' + process.env.SPACES_ID
  const get = (tail) => fetch(base + tail).then((r) => r.json())
  async function until(predicate) {
    const end = Date.now() + 10000
    while (Date.now() < end) {
      if (await predicate()) return
      await new Promise((resolve) => setTimeout(resolve, 100))
    }
    throw Error('Space state did not settle')
  }
  await page.locator('.space-entry').filter({ hasText: 'Family travel' }).click()
  const frame = page.frameLocator('iframe.space-frame')
  await frame.getByRole('heading', { name: 'My trip', exact: true }).waitFor()
  await page.getByRole('button', { name: 'Manage space', exact: true }).click()
  await page.getByRole('button', { name: 'Preview', exact: true }).click()
  await frame.getByRole('heading', { name: 'Preview trip', exact: true }).waitFor()
  await frame.getByLabel('New stop').fill('Preview only')
  await frame.getByRole('button', { name: 'Add stop', exact: true }).click()
  await frame.getByRole('alert').waitFor()
  assert.equal((await get('/data')).value.itinerary.length, 1, 'preview cannot write business records')
  await page.locator('.space-preview-note').getByRole('button', { name: 'Back', exact: true }).click()
  await page.getByRole('button', { name: 'Publish', exact: true }).click()
  await until(async () => (await get('')).revision === 2)
  await page.getByRole('button', { name: 'Use space', exact: true }).click()
  await frame.getByRole('heading', { name: 'Preview trip', exact: true }).waitFor()
  await frame.getByRole('button', { name: 'Edit note for Flight', exact: true }).click()
  await frame.getByRole('textbox', { name: 'Personal note', exact: true }).fill('Bring passport and tickets')
  await frame.getByRole('button', { name: 'Save note', exact: true }).click()
  await frame.getByText('Bring passport and tickets', { exact: true }).waitFor()
  await frame.getByRole('button', { name: 'Add Flight to calendar', exact: true }).click()
  await frame.getByRole('alert').waitFor()
  let actionRuns = await get('/action-runs')
  assert.equal(actionRuns[0].status, 'awaiting_confirmation', 'generated UI cannot approve its own action')
  await page.getByRole('button', { name: 'Manage space', exact: true }).click()
  await page.getByRole('button', { name: 'Approve action', exact: true }).click()
  await until(async () => (await get('/action-runs'))[0].status === 'succeeded')
  await page.getByRole('button', { name: 'Refresh now', exact: true }).click()
  await until(async () => (await get('/data')).value.itinerary[0].value.title === 'Updated flight')
  const current = (await get('/data')).value.itinerary[0]
  assert.equal(current.value.note, 'Bring passport and tickets', 'source refresh preserves personal note')
  const output = path.join(root, 'test-results/spaces')
  await fs.mkdir(output, { recursive: true })
  if (native)
    await app.evaluate(
      ({ session }, filename) => session.defaultSession.once('will-download', (_e, item) => item.setSavePath(filename)),
      path.join(output, 'travel-backup.json')
    )
  const download = native ? undefined : page.waitForEvent('download')
  await page.getByRole('button', { name: 'Back up and export', exact: true }).click()
  if (download) await (await download).saveAs(path.join(output, 'travel-backup.json'))
  await until(async () => (await get('/backups')).length > 0)
  await until(async () => (await get('/action-runs')).every((j) => !['queued', 'running'].includes(j.status)))
  await page.getByRole('button', { name: 'Use space', exact: true }).click()
  await frame.getByRole('button', { name: 'Edit note for Updated flight', exact: true }).click()
  await frame.getByRole('textbox', { name: 'Personal note', exact: true }).fill('Changed after backup')
  await frame.getByRole('button', { name: 'Save note', exact: true }).click()
  await frame.getByText('Changed after backup', { exact: true }).waitFor()
  await page.getByRole('button', { name: 'Manage space', exact: true }).click()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Restore backup', exact: true }).first().click()
  await until(async () => (await get('/data')).value.itinerary[0].value.note === 'Bring passport and tickets')
  assert.equal((await get('/refresh')).paused, true)
  await page.getByRole('button', { name: 'Use space', exact: true }).click()
  await frame.getByText('Bring passport and tickets', { exact: true }).waitFor()
  await page.screenshot({ path: path.join(output, native ? 'desktop-travel.png' : 'web-travel.png'), fullPage: true })
  console.log(
    (native ? 'Electron' : 'Browser') +
      ' travel flow passed: read-only preview, candidate publication, record edit, trusted approval, action result, source refresh, backup export and restore.'
  )
}
