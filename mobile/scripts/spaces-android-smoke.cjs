const assert = require('node:assert/strict')
const { execFileSync } = require('node:child_process')
const fs = require('node:fs')
const path = require('node:path')
const { startFixture } = require('../../desktop/scripts/controller-fixture.cjs')
const root = path.resolve(__dirname, '../..'),
  serial = process.env.SPACES_ANDROID_SERIAL || 'emulator-5580'
const adbPath = process.env.ADB || path.join(process.env.HOME, 'Library/Android/sdk/platform-tools/adb')
const adb = (...args) => execFileSync(adbPath, ['-s', serial, ...args], { encoding: 'utf8', timeout: 20000 })
const wait = (ms) => new Promise((r) => setTimeout(r, ms))
function nodes() {
  adb('shell', 'uiautomator', 'dump', '/sdcard/spaces-ui.xml')
  const xml = adb('shell', 'cat', '/sdcard/spaces-ui.xml')
  return [...xml.matchAll(/<node\b[^>]+>/g)].map(([tag]) =>
    Object.fromEntries([...tag.matchAll(/([\w-]+)="([^"]*)"/g)].map((m) => [m[1], m[2].replace(/&amp;/g, '&').replace(/&quot;/g, '"')]))
  )
}
async function find(labels, timeout = 20000) {
  const end = Date.now() + timeout
  while (Date.now() < end) {
    const matches = nodes().filter((n) => labels.some((label) => n.text === label || n['content-desc'] === label))
    const found = matches.find((n) => n.class === 'android.widget.EditText') ?? matches.find((n) => n.clickable === 'true') ?? matches[0]
    if (found) return found
    await wait(300)
  }
  throw Error('Android control not found: ' + labels.join(' / '))
}
async function tap(...labels) {
  const node = await find(labels)
  const b = node.bounds.match(/\d+/g).map(Number)
  adb('shell', 'input', 'tap', String(Math.floor((b[0] + b[2]) / 2)), String(Math.floor((b[1] + b[3]) / 2)))
  await wait(200)
}
function hideKeyboard() {
  const state = adb('shell', 'dumpsys', 'input_method')
  if (/mInputShown=true|isInputViewShown=true/.test(state)) adb('shell', 'input', 'keyevent', '4')
}
function type(text) {
  adb('shell', 'input', 'text', text.replace(/ /g, '%s'))
}
async function main() {
  assert.equal(adb('shell', 'getprop', 'sys.boot_completed').trim(), '1', 'start the isolated read-only emulator first')
  const fixture = await startFixture({ spaceBackend: process.env.SPACES_BACKEND })
  const backend = process.env.SPACES_BACKEND + '/v1/spaces/' + process.env.SPACES_ID
  const get = (tail) => fetch(backend + tail).then((r) => r.json())
  try {
    adb('reverse', 'tcp:8081', 'tcp:8081')
    adb('shell', 'settings', 'put', 'secure', 'show_ime_with_hard_keyboard', '1')
    try {
      adb('uninstall', 'com.gobot.mobile')
    } catch {}
    adb('install', '-r', path.join(root, 'mobile/android/app/build/outputs/apk/debug/app-debug.apk'))
    adb('shell', 'pm', 'clear', 'com.gobot.mobile')
    adb('shell', 'run-as', 'com.gobot.mobile', 'mkdir', '-p', 'shared_prefs')
    execFileSync(
      adbPath,
      ['-s', serial, 'shell', 'run-as', 'com.gobot.mobile', 'sh', '-c', "'cat > shared_prefs/com.gobot.mobile_preferences.xml'"],
      { input: '<?xml version="1.0" encoding="utf-8"?><map><string name="debug_http_host">10.0.2.2:8093</string></map>', timeout: 10000 }
    )
    adb('shell', 'am', 'start', '-n', 'com.gobot.mobile/.MainActivity')
    await wait(1500)
    for (let i = 0; i < 3; i++) {
      const permission = nodes().find((n) => n['resource-id']?.includes('permission_allow') && n.clickable === 'true')
      if (!permission) break
      const b = permission.bounds.match(/\d+/g).map(Number)
      adb('shell', 'input', 'tap', String((b[0] + b[2]) >> 1), String((b[1] + b[3]) >> 1))
      await wait(500)
    }
    adb('shell', 'am', 'force-stop', 'com.gobot.mobile')
    adb('shell', 'am', 'start', '-n', 'com.gobot.mobile/.MainActivity')
    await tap('Server address', '服务器地址')
    type(fixture.origin.replace('127.0.0.1', '10.0.2.2'))
    await tap('Account', '账号')
    type('desktop-fixture')
    hideKeyboard()
    await tap('Connect', '连接')
    console.log('Android: connected to isolated fixture')
    await tap('Me', '我的')
    await tap('Spaces', '空间')
    await tap('Family travel')
    await find(['My trip'], 30000)
    console.log('Android: opened generated travel interface')
    await tap('Edit note for Flight')
    adb('shell', 'input', 'swipe', '900', '1700', '900', '1100', '300')
    await tap('Personal note', 'Pack passport')
    adb('shell', 'input', 'keyevent', '123')
    adb('shell', 'input', 'keyevent', ...Array(40).fill('67'))
    type('Native passport note')
    console.log('Android: entered personal note')
    // Scroll the document while keeping the editor focused; don't send an
    // ambiguous global Back key while the IME is transitioning.
    adb('shell', 'input', 'swipe', '900', '1300', '900', '700', '300')
    await tap('Save note')
    const savedBy = Date.now() + 10000
    while (Date.now() < savedBy && (await get('/data')).value.itinerary[0].value.note !== 'Native passport note')
      await wait(200)
    assert.equal((await get('/data')).value.itinerary[0].value.note, 'Native passport note')
    console.log('Android: saved record through WebView bridge')
    await tap('Add Flight to calendar')
    assert.equal((await get('/action-runs'))[0].status, 'awaiting_confirmation')
    await tap('Manage space', '管理空间')
    // The manager is a scroll view; reveal the confirmation below build history.
    for (let i = 0; i < 5; i++) {
      const available = nodes()
      if (available.some((n) => n.text === 'Approve action' || n['content-desc'] === 'Approve action' || n.text === '确认执行')) break
      adb('shell', 'input', 'swipe', '500', '1600', '500', '600', '300')
    }
    await tap('Approve action', '确认执行')
    const deadline = Date.now() + 15000
    while (Date.now() < deadline) {
      if ((await get('/action-runs'))[0].status === 'succeeded') break
      await wait(300)
    }
    assert.equal((await get('/action-runs'))[0].status, 'succeeded')
    await tap('Use space', '使用空间')
    await find(['My trip'])
    await tap('Back', '返回')
    await tap('Family travel')
    await find(['Native passport note'])
    const output = path.join(root, 'test-results/spaces')
    fs.mkdirSync(output, { recursive: true })
    fs.writeFileSync(path.join(output, 'android-travel.png'), execFileSync(adbPath, ['-s', serial, 'exec-out', 'screencap', '-p']))
    console.log(
      'Android native flow passed: Controller connection, native directory, WebView record save, trusted action confirmation, action completion and reopen.'
    )
  } catch (e) {
    console.error(e)
    try {
      fs.writeFileSync('/tmp/spaces-android-failure.png', execFileSync(adbPath, ['-s', serial, 'exec-out', 'screencap', '-p']))
      console.error('Native UI at failure:', JSON.stringify(nodes(), null, 2).slice(0, 16000))
    } catch {}
    throw e
  } finally {
    adb('shell', 'am', 'force-stop', 'com.gobot.mobile')
    await fixture.close()
  }
}
main().catch((e) => {
  try {
    console.error(JSON.stringify(nodes(), null, 2).slice(0, 18000))
  } catch {}
  console.error(e)
  process.exitCode = 1
})
