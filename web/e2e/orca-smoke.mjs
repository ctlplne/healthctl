import { chromium } from 'playwright'
import { readFile } from 'node:fs/promises'
import { spawn, execFile } from 'node:child_process'
import { promisify } from 'node:util'
import { randomUUID } from 'node:crypto'
import assert from 'node:assert/strict'

// Run inside the disposable QA app's network namespace. Never accept a remote URL.
const base = 'http://127.0.0.1:8080'
const password = (await readFile('/dev/stdin', 'utf8')).trim()
assert.ok(password, 'Pass the isolated QA-owner credential on stdin.')
const browser = await chromium.launch({
  headless: false,
  executablePath: '/ms-playwright/chromium-1193/chrome-linux/chrome',
  args: [
    '--no-sandbox',
    '--force-renderer-accessibility',
    '--disable-dev-shm-usage',
  ],
})
const page = await browser.newPage()
const pause = (ms) => new Promise((r) => setTimeout(r, ms))
// The disposable Linux desktop must receive Tab as well as the browser.
// Never send text or any credential through the virtual keyboard.
const desktopTab = async () => {
  await promisify(execFile)('/usr/bin/python3', ['/ui/orca-key.py', 'tab'], { timeout: 5000 })
}
const readLog = () => readFile('/tmp/orca-events.log', 'utf8').catch(() => '')
let csrf = '',
  record,
  priorProvider,
  audio
const api = async (method, path, data) => {
  const response = await page.request.fetch(base + '/api' + path, {
    method,
    headers: { Origin: base, 'X-CSRF-Token': csrf },
    data,
  })
  assert.equal(
    response.status(),
    200,
    method + ' ' + path + ' status ' + response.status(),
  )
  return await response.json()
}
const tabTo = async (locator, name) => {
  await locator.waitFor({ state: 'visible' })
  for (let i = 0; i < 150; i++) {
    if (await locator.evaluate((el) => el === document.activeElement)) {
      await pause(950)
      return
    }
    await page.keyboard.press('Tab')
    await pause(35)
  }
  throw new Error('Keyboard focus never reached ' + name)
}
try {
  await page.goto(base)
  const user = page.getByRole('textbox', { name: 'Username', exact: true })
  await user.waitFor()
  await page.bringToFront()
  for (let i = 0; i < 50; i++) {
    if (/chromium|chrome/i.test(await readLog())) break
    await pause(200)
  }
  assert.ok(/chromium|chrome/i.test(await readLog()), 'Orca did not register the browser')
  await page.waitForLoadState('networkidle')
  const offset = (await readLog()).length
  audio = spawn('parec', [
    '--device=qa_output.monitor',
    '--format=s16le',
    '--channels=1',
    '--rate=16000',
  ])
  let samples = 0,
    nonSilent = 0
  audio.stdout.on('data', (b) => {
    for (let i = 0; i + 1 < b.length; i += 2) {
      samples++
      if (Math.abs(b.readInt16LE(i)) > 64) nonSilent++
    }
  })
  // Confirm keyboard focus and wait for Orca to actually announce each
  // field before moving on. Moving focus early can cancel queued speech.
  const announced = async (locator, label, press, minimum) => {
    const start = (await readLog()).length
    await press()
    const pressedAt = performance.now()
    // Desktop navigation reaches Chromium asynchronously. Keep the same
    // total focus interval and require the target to retain focus.
    for (let i = 0; press === desktopTab && i < 20; i++) {
      if (await locator.evaluate(el => el === document.activeElement)) break
      await pause(25)
    }
    if (!(await locator.evaluate(el => el === document.activeElement))) {
      console.error('Expected control offset', await locator.evaluate(el => {
        const order = Array.from(document.querySelectorAll('input,button,summary,a'))
        return order.indexOf(document.activeElement) - order.indexOf(el)
      }))
      assert.fail('Keyboard focus: ' + label)
    }
    await pause(Math.max(0, minimum - (performance.now() - pressedAt)))
    for (let n = 0; n < 50; n++) {
      const events = (await readLog()).slice(start).split('\n')
      if (events.some(line => /SPEECH OUTPUT:|SPEECH DISPATCHER.*speak/i.test(line)
        && line.toLowerCase().includes(label.toLowerCase()))) {
        assert.ok(await locator.evaluate(el => el === document.activeElement), 'Lost focus: ' + label)
        return
      }
      await pause(100)
    }
    const lines = (await readLog()).slice(start).split('\n')
    console.error('Focused',label,'log lines',lines.length,'focus events',lines.filter(l=>/focused/i.test(l)).length,
      'speech events',lines.filter(l=>/SPEECH OUTPUT:|SPEECH DISPATCHER.*speak/i.test(l)).length)
    // Count only fixed event types. Never copy log text, accessible values
    // or the contents of the speech stream into a failure report.
    const diagnostic = [
      ['button', /push button|push_button/i],
      ['named', /sign in/i],
      ['keyboard', /keyboard event|last input event was tab/i],
      ['changed', /locus.*focus.*changed/i],
      ['queued', /queue.*focus|matching focused event/i],
      ['ignored', /ignoring|ignored/i],
      ['suppressed', /not speaking|not presenting|suppress/i],
      ['focusMode', /focus mode/i],
      ['browseMode', /browse mode/i],
      ['inactive', /inactive|not active/i],
      ['loading', /loading document/i],
      ['exception', /traceback|exception/i],
    ].map(([key, pattern]) => [key, lines.filter(line => pattern.test(line)).length])
    console.error('Reader counters', JSON.stringify(Object.fromEntries(diagnostic)))
    assert.fail('Missing focused speech event: ' + label)
  }
  // Require both the virtual desktop keyboard and the browser-only path.
  // Neither run can satisfy the other run's announcement or focus checks.
  for (const [method, tab] of [
    ['desktop', desktopTab],
    ['browser', () => page.keyboard.press('Tab')],
  ]) {
    console.log('Reader keyboard', method)
    if (method === 'desktop') {
      // End automatic reading before the first Tab. Otherwise Orca can
      // move the caret back to the passage it was still reading.
      await promisify(execFile)('/usr/bin/python3', ['/ui/orca-key.py', 'stop'], { timeout: 5000 })
      await pause(400)
      await announced(page.getByRole('link', { name: 'Skip to content', exact: true }),
        'Skip to content', tab, 1200)
      await announced(page.locator('summary').filter({ hasText: 'Setup and troubleshooting' }),
        'Setup and troubleshooting', tab, 1200)
    }
    await announced(user, 'Username', method === 'desktop' ? tab : () => user.focus(), 1200)
    await announced(page.getByLabel('Password', {exact:true}), 'Password', tab, 1200)
    await announced(page.getByRole('button',{name:'Sign in',exact:true}), 'Sign in', tab, 1300)
  }
  // Authenticate by API so password characters never enter Orca's speech or debug log.
  const session = await api('POST', '/login', {
    username: 'synthetic-owner',
    password,
  })
  csrf = session.csrf
  priorProvider = (await api('GET', '/settings')).provider
  const provider = {
    kind: 'demo',
    model: 'synthetic',
    structured: 'auto',
    endpoint: '',
  }
  assert.ok(
    priorProvider?.kind,
    'Run the standard browser suite to provision the QA owner first',
  )
  await api('PUT', '/settings', { provider })
  const concern = 'My nose is runny and I keep sneezing.'
  record = await api('POST', '/encounters', {
    concern,
    age: 35,
    pregnancyRelated: false,
    urgentNow: false,
    background: '',
    noticeVersion: session.noticeVersion,
    requestId: randomUUID(),
    disclosedProvider: provider,
  })
  for (const text of ['Yesterday', 'After being outdoors'])
    record = await api('POST', '/encounters/' + record.id + '/actions', {
      action: 'answer',
      text,
      revision: record.revision,
      requestId: randomUUID(),
    })
  assert.equal(record.state, 'history_review')
  await page.reload()
  await tabTo(
    page.getByRole('button', { name: /My nose is runny and I keep sneezing/ }).first(),
    'Synthetic encounter',
  )
  await page.keyboard.press('Enter')
  await pause(240)
  // The review asks the app's own safety questions before the history can be
  // confirmed. Answer each one by keyboard, as a screen-reader user would.
  for (let asked = 0; asked < 6; asked++) {
    const question = page
      .getByRole('group')
      .filter({ has: page.getByRole('button', { name: 'Not sure', exact: true }) })
      .first()
    if (!(await question.count())) break
    await tabTo(question.getByRole('button', { name: 'No', exact: true }), 'Safety question')
    await page.keyboard.press('Enter')
    await pause(400)
  }
  await tabTo(page.getByRole('button', { name: 'No, nothing new or worse', exact: true }), 'Quick safety check')
  await page.keyboard.press('Enter')
  await pause(400)
  const targets = [
    [page.getByRole('button', { name: 'Confirm my history', exact: true }), 'Confirm my history'],
    [page.getByRole('checkbox', { name: /I understand these limits/ }), 'Assessment acknowledgment', 'Space'],
    ...[
      'Suggest topics',
      'Open visit report',
      'Clinician brief',
    ].map((name) => [page.getByRole('button', { name, exact: true }), name]),
  ]
  for (const [locator, name, key = 'Enter'] of targets) {
    await tabTo(locator, name)
    await page.keyboard.press(key)
    await pause(240)
  }
  const downloadLink = page.getByRole('link', {
    name: 'Download JSON',
    exact: true,
  })
  await tabTo(downloadLink, 'Download JSON')
  const download = page.waitForEvent('download')
  await page.keyboard.press('Enter')
  const exported = JSON.parse(
    await readFile(await (await download).path(), 'utf8'),
  )
  assert.equal(exported.id, record.id)
  assert.equal(exported.assessments.at(-1).items[0].name, 'Nasal allergies')
  await pause(1000)
  const spoken = (await readLog())
    .slice(offset)
    .split('\n')
    .filter((line) => /SPEECH OUTPUT:|SPEECH DISPATCHER.*speak/i.test(line))
  const labels = [
    'Skip to content',
    'Setup and troubleshooting',
    'Username',
    'Password',
    'Sign in',
    'nothing new or worse',
    'Confirm my history',
    'I understand these limits',
    'Suggest topics',
    'Open visit report',
    'Clinician brief',
    'Download JSON',
  ]
  for (const label of labels)
    assert.ok(
      spoken.some((l) => l.toLowerCase().includes(label.toLowerCase())),
      'Missing speech event: ' + label,
    )
  assert.ok(nonSilent > 300, 'No measurable synthesized speech audio')
  console.log(
    JSON.stringify({
      screenReader: 'Orca',
      engine: 'Speech Dispatcher / eSpeak NG',
      announcements: labels,
      interaction:
        'Keyboard history confirmation, estimate, clinician brief and downloaded report',
      sampleRate: 16000,
      recordedSamples: samples,
      nonSilentSamples: nonSilent,
    }),
  )
} finally {
  audio?.kill('SIGTERM')
  try {
    if (record) {
      const current = await api('GET', '/encounters/' + record.id)
      await api('DELETE', '/encounters/' + record.id, {
        revision: current.revision,
      })
    }
    if (priorProvider)
      await api('PUT', '/settings', { provider: priorProvider })
  } finally {
    await browser.close()
  }
}
