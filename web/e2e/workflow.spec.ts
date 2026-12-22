import { expect, test, type Page } from '@playwright/test'
import AxeBuilder from '@axe-core/playwright'
import { readFile, writeFile } from 'node:fs/promises'
import { readFileSync } from 'node:fs'
import { regionalMeasurement } from '../src/region'
import { randomUUID } from 'node:crypto'
const sample = 'My nose is runny and I keep sneezing.'
const owner = process.env.CLINICAL_E2E_OWNER || 'synthetic-owner'
const password = process.env.CLINICAL_E2E_PASSWORD
if (!password)
  throw new Error('Set CLINICAL_E2E_PASSWORD for the disposable QA owner.')
const fixture =
  process.env.CLINICAL_E2E_PROVIDER_URL || 'http://fixture:8090/v1'

const guidance = readFileSync(
  new URL('../../internal/clinical/model-guidance.txt', import.meta.url),
  'utf8',
).trim()
async function guidanceVisible(page: Page, scroll = false) {
  const banner = page.getByRole('note', { name: 'Model guidance' })
  if (scroll)
    await page.evaluate(() =>
      window.scrollTo(0, document.documentElement.scrollHeight),
    )
  await expect(banner).toHaveText(guidance)
  await expect(page.locator('#preview-notice')).toContainText('Free public preview (beta)')
  await expect(page.locator('#preview-notice')).toContainText('Verify findings with a qualified healthcare professional')
  const header = page.locator('#installation-guidance')
  await expect(header).toBeInViewport({ ratio: 1 })
  await expect
    .poll(() =>
      banner.evaluate((el) => {
        const b = el.getBoundingClientRect()
        const top = document.elementFromPoint(
          b.x + b.width / 2,
          b.y + b.height / 2,
        )
        const header = el.closest('#installation-guidance')!
        return Math.abs(header.getBoundingClientRect().top) <= 1 && el.contains(top)
      }),
    )
    .toBe(true)
  if (scroll) await page.evaluate(() => window.scrollTo(0, 0))
}
async function enter(page: Page) {
  await page.goto('/')
  await guidanceVisible(page)
  await page.getByLabel('Username', { exact: true }).fill(owner)
  await page.getByLabel('Password', { exact: true }).fill(password!)
  const setup = page.getByRole('button', { name: 'Create owner account' })
  if (await setup.count()) await setup.click()
  else await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(
    page.getByRole('heading', { name: 'Encounter journal' }),
  ).toBeVisible()
}
async function configure(page: Page, kind: 'demo' | 'compatible', model = '') {
  await page
    .getByRole('button', { name: 'Model settings', exact: true })
    .click()
  await guidanceVisible(page, true)
  await page
    .getByRole('combobox', { name: 'Provider', exact: true })
    .selectOption(kind)
  if (kind === 'compatible') {
    await page.getByLabel('Model identifier').fill(model)
    await page.getByLabel('Endpoint base URL').fill(fixture)
  }
  await page
    .getByRole('button', { name: 'Test connection', exact: true })
    .click()
  await expect(
    page.getByRole('status').filter({ hasText: /available|verified/ }),
  ).toBeVisible()
  await page.getByRole('button', { name: 'Save provider' }).click()
  await expect(
    page.getByRole('button', { name: 'New encounter' }),
  ).toBeVisible()
}
async function start(
  page: Page,
  opts: {
    concern?: string
    age?: number
    pregnant?: boolean
    urgent?: boolean
    reportFirst?: boolean
    answeredBy?: string
    checkSpeaker?: boolean
  } = {},
) {
  await page
    .getByRole('button', {
      name: opts.reportFirst ? 'Start with a report' : 'New encounter',
      exact: true,
    })
    .click()
  await guidanceVisible(page, true)
  if (opts.concern)
    await page
      .getByLabel(
        opts.reportFirst
          ? 'What would you like to understand?'
          : 'Chief concern',
      )
      .fill(opts.concern)
  if (opts.age) await page.getByLabel('Age in years').fill(String(opts.age))
  if (opts.answeredBy) {
    await page.getByLabel(/If you are answering for someone else/).fill(opts.answeredBy)
    const guide = page.getByRole('note', {name:'Writing for someone else'})
    await expect(guide).toBeVisible()
    if (opts.concern && !opts.reportFirst) {
      const box = page.getByLabel('Chief concern')
      await box.fill('I have a fictional change.')
      await expect(guide.getByRole('status')).toContainText('Check who each statement describes')
      await expect(box).toHaveValue('I have a fictional change.')
      const headingWidth = await guide.locator('strong').evaluate(el =>
        el.getBoundingClientRect().width / el.parentElement!.getBoundingClientRect().width)
      expect(headingWidth).toBeGreaterThan(0.7)
      await guide.screenshot({path:test.info().outputPath('carer-writing.png')})
      await box.fill(opts.concern)
      if (opts.checkSpeaker) await expect(guide.getByRole('status')).toContainText('Check who each statement describes')
      else await expect(guide.getByRole('status')).toBeEmpty()
    }
  }
  await page
    .getByRole('group', { name: 'Is the concern related to pregnancy?' })
    .getByLabel(opts.pregnant ? 'Yes' : 'No', { exact: true })
    .check()
  await page
    .getByRole('group', {
      name: 'Are you reporting a possible emergency right now?',
    })
    .getByLabel(opts.urgent ? 'Yes' : 'No', { exact: true })
    .check()
  await page.getByRole('checkbox').check()
  const response = page.waitForResponse(
    (r) =>
      new URL(r.url()).pathname === '/api/encounters' &&
      r.request().method() === 'POST',
  )
  await page
    .getByRole('button', {
      name: opts.reportFirst
        ? 'Create encounter and add report'
        : 'Start interview',
      exact: true,
    })
    .click()
  const creation = await response
  expect([200, 202]).toContain(creation.status())
  const e = await creation.json()
  await expect(
    page.getByRole('heading', { name: 'Encounter record' }),
  ).toBeVisible()
  await guidanceVisible(page, true)
  return e.id as string
}
// Reopening a direct visit URL must select that exact record. A row with
// the same concern can be a different visit.
async function reopen(page: Page, concern: string, id: string) {
  await expect(page).toHaveURL(new RegExp('/encounters/' + id + '(?:/|$)'))
  await expect(page.getByRole('heading', { name: 'Encounter record' })).toBeVisible()
  await expect(page.getByRole('heading', { name: concern, exact: true })).toBeVisible()
}
async function remove(page: Page) {
  await page.getByText('Manage encounter', { exact: true }).click()
  await page
    .getByRole('button', { name: 'Delete encounter', exact: true })
    .click()
  await page.getByRole('button', { name: 'Delete permanently' }).click()
  await expect(
    page.getByRole('heading', { name: 'Encounter journal' }),
  ).toBeVisible()
}
async function finishBackground(page: Page) {
  for (const [question, answer] of [
    [
      'What medicines or supplements do you take?',
      'I take no medicines or supplements.',
    ],
    ['What allergies do you know you have?', 'Not sure'],
    ['What ongoing health conditions do you have?', 'Not applicable'],
    ['What operations have you had in the past?', 'Skip this question'],
  ]) {
    await expect(
      page.getByRole('heading', { name: question, exact: true }),
    ).toBeVisible()
    await expect(page.getByLabel('Your answer', { exact: true })).toHaveCount(0)
    await page.getByRole('button', { name: answer, exact: true }).click()
    await page.getByRole('button', { name: 'Save answer' }).click()
  }
}
// The app asks its own safety question before a history can be confirmed.
async function confirmHistory(page: Page) {
  await expect(page.getByRole('heading', { name: 'A quick safety check' })).toBeVisible()
  await page.getByRole('button', { name: 'No, nothing new or worse' }).click()
  await page.getByRole('button', { name: 'Confirm my history' }).click()
}
async function reviewAndAssess(page: Page) {
  await confirmHistory(page)
  await acknowledgeAndAssess(page)
}
async function acknowledgeAndAssess(page: Page) {
  const choice = page.getByRole('checkbox', { name: /I understand these limits/ })
  const submit = page.getByRole('button', { name: 'Suggest topics' })
  await expect(choice).not.toBeChecked()
  await expect(submit).toBeDisabled()
  await choice.check()
  await submit.click()
}
async function grabReport(page: Page) {
  await page
    .getByRole('navigation', { name: 'Encounter sections' })
    .getByRole('button', { name: 'Report', exact: true })
    .click()
  await guidanceVisible(page, true)
  const download = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download JSON' }).click()
  return JSON.parse(await readFile((await (await download).path())!, 'utf8'))
}
async function layoutFits(page: Page) {
  const layout = await page.evaluate(() => ({
    viewport: window.innerWidth,
    width: document.documentElement.scrollWidth,
    overflow: Array.from(document.querySelectorAll('body *'))
      .filter(node=>node.getBoundingClientRect().right>window.innerWidth)
      .map(node=>[node.tagName,node.getAttribute('class'),node.getBoundingClientRect().right])
      .slice(0,12),
  }))
  expect(layout.width, JSON.stringify(layout)).toBeLessThanOrEqual(layout.viewport)
}
test('Owner setup and synthetic encounter through correction, print, export, resume and deletion', async ({
  page,
}, info) => {
  const unexpected: string[] = []
  page.on('pageerror', (e) => unexpected.push(e.message))
  await enter(page)
  await configure(page, 'demo')
  const id = await start(page)
  await layoutFits(page)
  await page.getByRole('button', { name: 'Yesterday', exact: true }).click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await page
    .getByRole('button', { name: 'After being outdoors', exact: true })
    .click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await finishBackground(page)
  await reviewAndAssess(page)
  await expect(
    page.getByRole('heading', { name: 'Nasal allergies', exact: true }),
  ).toBeVisible()
  const exercise = page.getByText('Fictional BMI exercise', {exact:true})
  await exercise.click()
  await page.getByLabel('Fictional height').fill('180')
  await page.getByLabel('Fictional weight').fill('81')
  await page.getByLabel('Unit for height').selectOption('cm')
  await page.getByLabel('Unit for weight').selectOption('kg')
  await page.getByRole('button',{name:'Calculate and save BMI'}).click()
  await expect(page.getByText('25.0 kg/m²',{exact:true})).toBeVisible()
  await exercise.click()
  const first = await grabReport(page)
  expect(JSON.stringify(first)).not.toContain('kg/m²')
  expect(
    first.answers
      .filter(
        (a: { questionSource?: { key: string } }) =>
          a.questionSource?.key === 'background',
      )
      .map((a: { disposition: string }) => a.disposition),
  ).toEqual(['none', 'unknown', 'not_applicable', 'skipped'])
  expect(first.exportVersion).toBe('clinical-history/1')
  const saving = page.waitForEvent('download')
  await page.getByRole('button',{name:'Save history with sources (v2)'}).click()
  const newest = JSON.parse(await readFile((await (await saving).path())!, 'utf8'))
  expect(newest.exportVersion).toBe('clinical-history/2')
  expect(newest.originProfile).toBe('clinical-history/origins-2')
  for (const pointer of ['/assessments/0/items/0/explanation','/assessments/0/items/0/limitations/0','/concern']) {
    expect(newest.sentenceOrigins.some((o:{pointer:string;current:boolean})=>o.pointer===pointer && o.current)).toBe(true)
  }
  expect(newest.sentenceOrigins.some((o:{pointer:string})=>o.pointer==='/answers/0/text')).toBe(true)
  expect(newest.warnings).toEqual(first.warnings)
  expect(newest.facts).toEqual(first.facts)
  expect((await page.request.get('/api/encounters/'+id+'/export?schema=2&revision=0')).status()).toBe(409)
  expect((await page.request.get('/api/encounters/'+id+'/export?schema=99')).status()).toBe(400)
  expect(first.modelGuidance).toBe(guidance)
  expect(first.reviewStatus).toBe('not_clinician_reviewed')
  expect(first.notice).toContain('verify the findings before making care decisions')
  expect(first.previewNotice).toContain('a ctlplne studio product')
  expect(first.assessments.at(-1).items).toHaveLength(2)
  await page.emulateMedia({ media: 'print' })
  await expect(page.locator('.print-only')).toContainText('Nasal allergies')
  await expect(page.locator('.print-only')).toContainText('Generated with healthctl ' + newest.assessments[0].provider.appVersion)
  await expect(page.locator('.print-only')).toContainText(
    'not reviewed by a healthcare professional',
    { ignoreCase: true },
  )
  const pdf = await page.pdf({
    format: 'A4',
    path: info.outputPath('synthetic-report.pdf'),
  })
  expect(pdf.subarray(0, 4).toString()).toBe('%PDF')
  await page.emulateMedia({ media: 'screen' })
  if (info.project.name === 'desktop') {
    const viewport = page.viewportSize()!
    await page.setViewportSize({ width: 1280, height: 720 })
    await page
      .getByRole('button', { name: 'Clinician brief', exact: true })
      .click()
    await page.emulateMedia({ media: 'print' })
    await expect(page.locator('.print-only article.brief')).toContainText(
      'Nasal allergies',
    )
    await page.evaluate(() => document.fonts.ready)
    await page.pdf({
      format: 'A4',
      preferCSSPageSize: true,
      printBackground: true,
      path: info.outputPath('synthetic-nasal-clinician-brief.pdf'),
    })
    await page.emulateMedia({ media: 'screen' })
    await page.setViewportSize(viewport)
  }
  await page.getByRole('button', { name: 'Pause and return' }).click()
  await page.reload()
  await page
    .getByRole('button', { name: new RegExp(sample.replace(/[.]/g, '')) })
    .first()
    .click()
  await page
    .getByRole('navigation', { name: 'Encounter sections' })
    .getByRole('button', { name: 'History review' })
    .click()
  await page
    .getByRole('button', { name: 'Correct finding: Runny nose' })
    .click()
  const correctedWording =
    'My nose was runny yesterday. <b>synthetic wording</b>'
  await page.getByLabel('Corrected wording').fill(correctedWording)
  await page.getByRole('button', { name: 'Save correction' }).click()
  await expect(page.locator('.screen-encounter')).toContainText(
    'The earlier topics are outdated',
  )
  await expect(
    page
      .locator('.screen-encounter blockquote')
      .filter({ hasText: correctedWording }),
  ).toBeVisible()
  await expect(
    page.locator('b').filter({ hasText: 'synthetic wording' }),
  ).toHaveCount(0)
  await reviewAndAssess(page)
  await expect(
    page.getByRole('heading', {
      name: 'More information is needed before topics can be suggested',
    }),
  ).toBeVisible()
  await page.getByText('Compare topic versions', { exact: true }).click()
  const differences = page.locator('details').filter({
    has: page.getByText('Compare topic versions', { exact: true }),
  })
  await expect(differences).toContainText('Nasal allergies')
  await expect(differences).toContainText(correctedWording)
  const next = await grabReport(page)
  expect(next.id).toBe(id)
  expect(first.assessmentAcknowledgments).toHaveLength(1)
  expect(next.assessmentAcknowledgments.map((a: { historyRevision: number }) => a.historyRevision))
    .toEqual([first.historyRevision, next.historyRevision])
  expect(next.historyRevision).toBeGreaterThan(first.historyRevision)
  expect(next.assessments[0]).toEqual(first.assessments[0])
  expect(next.assessments.at(-1).historyRevision).toBe(next.historyRevision)
  await layoutFits(page)
  await remove(page)
  const deleted = await page.request.get('/api/encounters/' + id + '/export')
  expect(deleted.status()).toBe(404)
  await page.getByRole('button', { name: 'Sign out' }).click()
  await expect(
    page.getByRole('button', { name: 'Sign in', exact: true }),
  ).toBeVisible()
  expect(
    (await (await page.request.get('/api/session')).json()).authenticated,
  ).toBe(false)
  expect(
    (await page.request.get('/api/encounters/' + id + '/export')).status(),
  ).toBe(401)
  expect(unexpected).toEqual([])
})
test('Unfinished reports remain downloadable and the final link follows the displayed revision', async ({ page }) => {
  await enter(page)
  await configure(page, 'compatible', 'fixture-slow-interview')
  const id = await start(page, { concern: 'Fictional export ' + randomUUID(), age: 37 })
  const path = '/api/encounters/' + id
  await page.getByRole('navigation', { name: 'Encounter sections' }).getByRole('button', { name: 'Report', exact: true }).click()
  const unfinished = page.getByRole('link', { name: 'Save unfinished history (JSON)', exact: true })
  const completed = page.getByRole('link', { name: 'Download JSON', exact: true })
  await expect(unfinished).toBeVisible()
  await expect(completed).toHaveCount(0)
  const oldLink = await unfinished.getAttribute('href')
  const first = page.waitForEvent('download')
  await unfinished.click()
  const initial = JSON.parse(await readFile((await (await first).path())!, 'utf8'))
  expect(initial.pending).toBe('interview')
  expect(oldLink).toBe(path + '/export?revision=' + initial.revision)
  await expect(completed).toBeVisible({ timeout: 10000 })
  await expect(unfinished).toHaveCount(0)
  const refused = await page.request.get(oldLink!)
  expect(refused.status()).toBe(409)
  expect(refused.headers()['content-disposition']).toBeUndefined()
  const current = await grabReport(page)
  expect(current.id).toBe(id)
  expect(current.revision).toBeGreaterThan(initial.revision)
  expect(current.pending).toBeFalsy()
  expect(await completed.getAttribute('href')).toBe(path + '/export?revision=' + current.revision)
  await remove(page)
})

test('Urgent screen interrupts the interview and persists in print and JSON after the user requests an estimate', async ({
  page,
}, info) => {
  await enter(page)
  await configure(page, 'compatible', 'fixture-urgent-supported')
  await start(page, { concern: sample, age: 35, urgent: true })
  const warning = page.getByRole('alert').filter({ hasText: 'Urgent warning' })
  await warning.scrollIntoViewIfNeeded()
  await expect(warning).toBeVisible()
  await guidanceVisible(page)
  await page.screenshot({
    path: info.outputPath('guidance-and-urgent-warning.png'),
  })
  await page.getByRole('button', { name: 'Review my history' }).click()
  await confirmHistory(page)
  await expect(warning).toBeVisible()
  await expect(page.getByRole('checkbox', { name: /I understand these limits/ })).not.toBeChecked()
  await page.locator('.assessment-request').screenshot({ path: info.outputPath('assessment-choice.png') })
  await page.getByRole('button', { name: 'Open my report instead' }).click()
  const historyOnly = await grabReport(page)
  expect(historyOnly.assessments).toHaveLength(0)
  expect(historyOnly.assessmentAcknowledgments ?? []).toHaveLength(0)
  expect(historyOnly.warnings.some((w: { active: boolean }) => w.active)).toBe(true)
  await page.getByRole('button', { name: 'History review', exact: true }).click()
  await acknowledgeAndAssess(page)
  await expect(
    page.getByRole('alert').filter({ hasText: 'Urgent warning' }),
  ).toBeVisible()
  await expect(
    page
      .locator('.encounter-content')
      .getByRole('complementary', { name: 'Active urgent warning' }),
  ).toBeVisible()
  const r = await grabReport(page)
  expect(r.warnings.some((w: { active: boolean }) => w.active)).toBeTruthy()
  expect(r.assessments.length).toBe(1)
  expect(
    r.assessments[0].items.map((item: { name: string }) => item.name),
  ).toContain('Nasal allergies')
  expect(r.assessments[0].destination.model).toBe('fixture-urgent-supported')
  expect(r.runningContent).toMatch(/^sha256:[0-9a-f]{64}$/)
  expect(r.assessments[0].contentEdition).toBe(r.runningContent)
  expect(r.warnings.find((w: { active: boolean }) => w.active).contentEdition).toBe(r.runningContent)
  const edition = 'Content ' + r.runningContent.slice(7, 19)
  const metadata = page.locator('.screen-encounter .report-document .estimate > .metadata').filter({ hasText: 'Topics version' })
  await expect(metadata).toContainText(edition)
  await metadata.screenshot({ path: info.outputPath('content-edition.png') })
  await page.emulateMedia({ media: 'print' })
  await expect(page.locator('.print-only .estimate')).toContainText(edition)
  await expect(page.locator('.print-only')).toContainText('Active warning')
  await page.pdf({
    format: 'A4',
    path: info.outputPath('synthetic-urgent-report.pdf'),
  })
  await page.emulateMedia({ media: 'screen' })
  await remove(page)
})
test('A failed assessment needs a fresh acknowledgment to retry', async ({ page }) => {
  await enter(page)
  await configure(page, 'compatible', 'fixture-assessment-fail-once')
  const id = await start(page, { concern: 'Synthetic assessment retry ' + randomUUID(), age: 35, urgent: true })
  await page.getByRole('button', { name: 'Review my history' }).click()
  await reviewAndAssess(page)
  const retry = page.getByRole('button', { name: 'Request topics again' })
  const choice = page.getByRole('checkbox', { name: /I understand these limits/ })
  await expect(retry).toBeVisible()
  await expect(retry).toBeDisabled()
  await expect(choice).not.toBeChecked()
  const path = '/api/encounters/' + id
  const failed = await (await page.request.get(path)).json()
  const session = await (await page.request.get('/api/session')).json()
  const rejected = await page.request.post(path + '/actions', {
    headers: { 'X-CSRF-Token': session.csrf },
    data: { action: 'retry', revision: failed.revision, requestId: randomUUID() },
  })
  expect(rejected.status()).toBe(400)
  expect((await (await page.request.get(path)).json()).revision).toBe(failed.revision)
  await choice.check()
  await retry.click()
  await expect(page.getByRole('heading', { name: 'More information is needed before topics can be suggested' })).toBeVisible()
  const report = await grabReport(page)
  expect(report.assessmentAcknowledgments).toHaveLength(2)
  expect(report.assessments).toHaveLength(1)
  await remove(page)
})
test('Compatible endpoint rejection, recovery and explicit destination changes', async ({
  page,
}, info) => {
  const concern =
    // Privacy masking deliberately removes "mobile" and its following identifier.
    // Keep the trial number outside that span for the fail-once provider.
    'Synthetic timing question trial ' + info.repeatEachIndex + ' attempt ' +
    info.retry + ' ' + info.project.name + ' ' + randomUUID()
  await enter(page)
  await configure(page, 'compatible', 'fixture-fail-once')
  const id = await start(page, { concern, age: 38 })
  await expect(
    page.getByRole('button', { name: 'Retry provider request' }),
  ).toBeVisible()
  await guidanceVisible(page, true)
  await page.reload()
  await reopen(page, concern, id)
  await expect(page.getByRole('alert').filter({hasText:'plan allowance or incur another charge'})).toBeVisible()
  await page.getByRole('button', { name: 'Retry provider request' }).click()
  await expect(
    page.getByRole('heading', {
      name: 'When did you first notice the change?',
    }),
  ).toBeVisible()
  await page.getByRole('button', { name: 'Pause and return' }).click()
  await configure(page, 'compatible', 'fixture-ok')
  const before = await (await page.request.get('/api/encounters/' + id)).json()
  expect(before.provider.model).toBe('fixture-fail-once')
  await page.getByRole('button', { name: new RegExp(concern) }).click()
  await page.getByText('Manage encounter', { exact: true }).click()
  await page
    .getByRole('button', { name: 'Change provider', exact: true })
    .click()
  const change = page.getByRole('button', { name: 'Confirm provider change' })
  await expect(change).toBeDisabled()
  await page.getByLabel('I agree to send this encounter').check()
  await change.click()
  await expect(
    page.locator('.record-aside dd').filter({ hasText: 'fixture-ok' }),
  ).toBeVisible()
  const after = await (await page.request.get('/api/encounters/' + id)).json()
  expect(after.providerChanges).toHaveLength(1)
  const changeEntry = page
    .locator('.manage li')
    .filter({ hasText: 'From OpenAI-compatible endpoint' })
  await expect(changeEntry).toContainText('fixture-fail-once')
  await expect(changeEntry).toContainText('fixture-ok')
  await expect(changeEntry).toContainText(fixture)
  expect(
    after.answers.filter(
      (a: { kind: string; text: string }) =>
        a.kind === 'concern' && a.text === concern,
    ),
  ).toHaveLength(1)
  await page
    .getByRole('button', { name: 'Delete encounter', exact: true })
    .click()
  await page.getByRole('button', { name: 'Delete permanently' }).click()
  await expect(
    page.getByRole('heading', { name: 'Encounter journal' }),
  ).toBeVisible()
})

test('Outside-scope history stays exportable and a corrected intake reopens the adult workflow', async ({
  page,
}) => {
  await enter(page)
  await configure(page, 'demo')
  await start(page, { age: 16 })
  await expect(page.locator('.screen-encounter')).toContainText(
    'History-only encounter',
  )
  const initial = await grabReport(page)
  expect(initial.age).toBe(16)
  expect(initial.state).toBe('unsupported_scope')
  expect(initial.assessments).toHaveLength(0)
  await page
    .getByRole('navigation', { name: 'Encounter sections' })
    .getByRole('button', { name: 'History review' })
    .click()
  await page.getByRole('button', { name: 'Correct intake details' }).click()
  await page.getByLabel('Corrected age in years').fill('35')
  await page.getByRole('button', { name: 'Save intake correction' }).click()
  await expect(
    page.getByRole('heading', {
      name: 'When did the runny nose and sneezing begin?',
    }),
  ).toBeVisible()
  const corrected = await grabReport(page)
  expect(corrected.age).toBe(35)
  expect(corrected.historyRevision).toBeGreaterThan(initial.historyRevision)
  await remove(page)
  await start(page, { age: 34, pregnant: true })
  await expect(page.locator('.screen-encounter')).toContainText('History-only encounter')
  const restricted = await grabReport(page)
  expect(restricted.pregnancyRelated).toBe(true)
  expect(restricted.state).toBe('unsupported_scope')
  expect(restricted.assessments).toHaveLength(0)
  await remove(page)
})

const openSection = (page: Page, name: string) =>
  page
    .getByRole('navigation', { name: 'Encounter sections' })
    .getByRole('button', { name, exact: true })
    .click()
async function pasteReport(
  page: Page,
  text: string,
  identity: string,
  priority: string,
) {
  const upload = page.locator('.source-workspace form').first()
  await upload.getByRole('radio', { name: 'Paste text' }).check()
  await upload.getByLabel('Report text').fill(text)
  await upload
    .getByRole('combobox', { name: 'Whose report is this?' })
    .selectOption(identity)
  await upload
    .getByLabel('What prompted this test or visit?')
    .fill('Synthetic pre-visit test')
  await upload.getByLabel('What would you like to understand?').fill(priority)
  await upload.getByRole('button', { name: 'Read report locally' }).click()
  await expect(
    page.getByText('Original passages and transcriptions', { exact: true }),
  ).toBeVisible()
}
test('Backup status recovers without hiding the journal and uses desktop instructions', async ({page}, info) => {
  let checks = 0
  // The mounted package tests separately check the live launcher response.
  await page.route('**/api/installation/safety', async route => {
    checks++
    if (checks === 1) return route.fulfill({status:503,json:{error:'Temporary fixture outage'}})
    if (checks === 2) return route.fulfill({json:{
      desktopArchive:true,
      recoveryKit:{confirmed:false,needsRecheck:false},
      backup:{state:'missing',recorded:false},
    }})
    return route.continue()
  })
  await enter(page)
  const panel = page.locator('.installation-safety')
  await expect(panel.getByRole('alert')).toContainText('Could not check recovery')
  await panel.getByRole('button',{name:'Retry backup check'}).click()
  await expect(panel).toContainText('Back up workspace')
  await expect(panel).toContainText('Restore a backup')
  await expect(panel).toContainText('No successful backup')
  await expect(panel).not.toContainText('python3')
  await layoutFits(page)
  await panel.evaluate(element=>element.scrollIntoView({block:'center',behavior:'instant'}))
  await panel.screenshot({path:info.outputPath('launcher-recovery.png')})
  await panel.getByRole('button',{name:'Recheck backup status'}).click()
  await expect(panel.getByLabel('Recovery kit fingerprint')).toBeVisible()
  await expect(panel).toContainText('python3 scripts/recovery_kit.py')
  await expect(page.getByRole('heading',{name:'Encounter journal'})).toBeVisible()
})

test('Report-first visit retains a personal warning separately after an ownership correction', async ({page}, info) => {
  await enter(page)
  await configure(page, 'demo')
  await start(page, {reportFirst:true, age:34, concern:'A fictional review.'})
  await pasteReport(page,'Sample Q | Trace','self','Check the original text')
  const row = page.locator('.passage-card').filter({hasText:'Sample Q'})
  await row.getByRole('button',{name:'Review entry'}).click()
  await row.getByLabel('Printed name or finding').fill('Sample Q')
  await expect(row).toContainText('A warning about your own comment stays active')
  const note = 'I have chest\u00a0pain now.'
  await row.getByLabel('Correction or disagreement').fill(note)
  await row.getByRole('button',{name:'Confirm transcription'}).click()
  const warning = page.getByRole('alert').filter({hasText:'Urgent warning'})
  await expect(warning).toBeVisible()
  await openSection(page,'Source reports')
  const owner = page.getByRole('combobox',{name:'Report belongs to'})
  await owner.selectOption('other')
  await expect(row.getByRole('button',{name:'Review entry'})).toBeDisabled()
  await expect(owner).toHaveValue('other')
  const notice = page.getByText('A warning about your comment is still active',{exact:true})
  await expect(notice).toBeVisible()
  await expect(warning).toBeVisible()
  await layoutFits(page)
  await expect(page.getByRole('combobox',{name:'Saved report'}).locator('option:checked')).toHaveText('pasted-report.txt · 1 source passage')
  const panel = page.locator('.source-workspace section.panel').filter({has:owner})
  await panel.evaluate(element=>element.scrollIntoView({block:'start',behavior:'instant'}))
  await panel.screenshot({path:info.outputPath('comment-warning.png')})
  const first = await grabReport(page)
  expect(first.warnings).toMatchObject([{active:true,rule:'report_review_comment',quote:note,policyVersion:'development-9'}])
  await page.reload()
  await expect(warning).toBeVisible()
  const again = await grabReport(page)
  expect(again.warnings).toEqual(first.warnings)
  await page.emulateMedia({media:'print'})
  await expect(page.locator('.print-only')).toContainText('Active warning')
})

test('Report-first visit keeps an inspected source through questions, handoff, scoped access, correction and follow-up', async ({
  page,
  request,
}, info) => {
  await enter(page)
  await configure(page, 'demo')
  const id = await start(page, {
    reportFirst: true,
    age: 34,
    concern: 'It burns when I urinate.',
  })
  await pasteReport(
    page,
    'Patient name: Fictional Example\nSpecimen collection: 2026-11-18\nLeukocyte esterase | Trace',
    'unknown',
    'Understand the sample in the context of symptoms',
  )
  const row = page
    .locator('.passage-card')
    .filter({ hasText: 'Leukocyte esterase' })
  const originalDownload = page.waitForEvent('download')
  await page.getByRole('link', { name: 'Download original' }).click()
  const original = await originalDownload
  expect(original.suggestedFilename()).toBe('pasted-report.txt')
  expect(await readFile((await original.path())!, 'utf8')).toBe(
    'Patient name: Fictional Example\nSpecimen collection: 2026-11-18\nLeukocyte esterase | Trace',
  )
  await expect(row.getByRole('button', { name: 'Review entry' })).toBeDisabled()
  await page
    .getByRole('combobox', { name: 'Report belongs to' })
    .selectOption('self')
  await row.getByRole('button', { name: 'Review entry' }).click()
  await row.getByLabel('Printed name or finding').fill('Leukocyte esterase')
  await row.getByLabel('Result as printed').fill('Trace')
  await row.getByLabel('Specimen collection date').fill('2026-11-18')
  await row.getByLabel('I’m unsure of this transcription').uncheck()
  await row.getByRole('button', { name: 'Confirm transcription' }).click()
  await row.getByLabel('Select for model').check()
  await page
    .getByRole('button', { name: 'Preview selected extracts (1)' })
    .click()
  const disclosure = page.locator('.source-workspace .preview-box')
  await expect(disclosure).toContainText('Trace')
  await expect(disclosure).not.toContainText('Fictional Example')
  await disclosure.getByRole('checkbox').focus()
  await page.keyboard.press('Space')
  await disclosure
    .getByRole('button', { name: 'Approve selected extracts' })
    .click()
  await page.getByRole('button', { name: 'Continue to interview' }).click()
  await expect(
    page.getByRole('heading', {
      name: /Did you have any symptoms around the time this sample was collected/,
    }),
  ).toBeVisible()
  await page.getByText('Why this question?', { exact: true }).click()
  await page.getByRole('button', { name: 'Open the report passage' }).click()
  await expect(row).toBeFocused()
  await openSection(page, 'Interview')
  await page
    .getByRole('button', { name: 'Before the sample', exact: true })
    .click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await finishBackground(page)
  await reviewAndAssess(page)
  await expect(
    page.getByRole('heading', { name: 'Bladder infection', exact: true }),
  ).toBeVisible()
  const first = await grabReport(page)
  expect(first.assessments.at(-1).items[0].supporting).toContain(
    first.reportReviews.at(-1).factId,
  )
  await page
    .getByRole('button', { name: 'Clinician brief', exact: true })
    .click()
  await expect(page.locator('.screen-encounter article.brief')).toContainText(
    'Understand the sample',
  )
  const directory = page.locator('.screen-encounter article.brief .guidance-links')
  await directory.getByText('Guidance for this concern · India').click()
  await expect(directory.getByRole('link')).toHaveCount(2)
  await expect(directory.getByRole('link').first()).toHaveAttribute('referrerpolicy','no-referrer')
  await expect(directory.getByRole('link').first()).toHaveAttribute('href',/^https:\/\/www\.icmr\.gov\.in\/[^?]+\.pdf$/)
  await expect(directory).toContainText('Mapping awaiting clinical review')
  await layoutFits(page)
  await directory.screenshot({path:info.outputPath('guidance.png')})
  await guidanceVisible(page, true)
  await page.emulateMedia({ media: 'print' })
  await expect(page.locator('.print-only')).toContainText('Pre-visit brief')
  await page.pdf({
    format: 'A4',
    path: info.outputPath('synthetic-clinician-brief.pdf'),
  })
  await page.emulateMedia({ media: 'screen' })
  await page.getByRole('button', { name: 'Preview FHIR document' }).click()
  await expect(
    page.getByText('Mapping limitations', { exact: true }),
  ).toBeVisible()
  await expect(
    page.getByRole('link', { name: 'Download FHIR R4' }),
  ).toBeVisible()
  await page.getByText('Read-only brief access', { exact: true }).click()
  await page.getByRole('button', { name: 'Grant access to this brief' }).click()
  const token = await page.getByLabel('One-time token').inputValue()
  const external = await request.get('/api/integration/brief', {
    headers: { Authorization: 'Bearer ' + token },
  })
  expect(external.status()).toBe(200)
  expect((await external.json()).id).toBe(id)
  expect(await external.json()).not.toHaveProperty('guidance')
  await page.getByRole('button', { name: 'Revoke brief access' }).click()
  await expect(
    page.getByRole('button', { name: 'Grant access to this brief' }),
  ).toBeVisible()
  expect(
    (
      await request.get('/api/integration/brief', {
        headers: { Authorization: 'Bearer ' + token },
      })
    ).ok(),
  ).toBeFalsy()
  await openSection(page, 'Follow-up')
  await page.getByLabel('Outcome date').fill('2026-11-20')
  await page
    .getByLabel('What happened?')
    .fill('I reviewed the fictional sample at my appointment.')
  await page.getByRole('button', { name: 'Save follow-up' }).click()
  await expect(
    page
      .locator('.history-row')
      .filter({ hasText: 'I reviewed the fictional sample' }),
  ).toBeVisible()
  // Bind a second grant to the exact revision after follow-up, then
  // invalidate it by withdrawing a source without an explicit revoke.
  await openSection(page, 'Report')
  await page.getByRole('button', { name: 'Clinician brief', exact: true }).click()
  const sharing = page.locator('details').filter({has:page.getByText('Read-only brief access',{exact:true})}).last()
  if (await sharing.getAttribute('open') === null) await sharing.locator('summary').first().click()
  await page.getByRole('button', { name: 'Grant access to this brief' }).click()
  const beforeWithdrawal = await page.getByLabel('One-time token').inputValue()
  const readPrevious = () => request.get('/api/integration/brief', {
    headers: { Authorization: 'Bearer ' + beforeWithdrawal },
  })
  expect((await readPrevious()).status()).toBe(200)
  await openSection(page, 'Source reports')
  await row.getByRole('button', { name: 'Withdraw entry' }).click()
  await expect(page.locator('.screen-encounter')).toContainText(
    'The earlier topics are outdated',
  )
  expect((await readPrevious()).status()).toBe(401)
  const withdrawn = await (await page.request.get('/api/encounters/' + id)).json()
  expect(withdrawn.historyRevision).toBeGreaterThan(first.historyRevision)
  expect(withdrawn.confirmedRevision).not.toBe(withdrawn.historyRevision)
  const retired = first.reportReviews.at(-1).factId
  expect(withdrawn.facts).toContainEqual(expect.objectContaining({ id: retired, active: false }))
  await page.getByRole('button', { name: 'Add report', exact: true }).click()
  await pasteReport(
    page,
    'Visit note: I had a blood clot.',
    'self',
    'Correct the family history',
  )
  const second = page
    .locator('.passage-card')
    .filter({ hasText: 'I had a blood clot' })
  await second.getByRole('button', { name: 'Review entry' }).click()
  await second.getByLabel('Printed name or finding').fill('Prior clot')
  await second
    .getByLabel('Who does the finding describe?')
    .selectOption('family')
  await second
    .getByLabel('Correction or disagreement')
    .fill('My father had a blood clot. This line concerns family history.')
  await second.getByRole('button', { name: 'Confirm transcription' }).click()
  await expect(second).toContainText('Family history')
  const after = await grabReport(page)
  expect(after.assessments[0]).toEqual(first.assessments[0])
  expect(after.outcomes).toHaveLength(1)
  expect(
    after.answers.some(
      (a: { sourceOutdated?: boolean; text: string }) =>
        a.sourceOutdated && a.text === 'Before the sample',
    ),
  ).toBeTruthy()
  expect(
    after.reportReviews.some(
      (r: { active: boolean; row: { subject: string } }) =>
        r.active && r.row.subject === 'family',
    ),
  ).toBeTruthy()
  await page.getByRole('button', { name: 'Provenance appendix' }).click()
  await expect(
    page.locator('.screen-encounter .report-document'),
  ).toContainText('My father had a blood clot')
  await guidanceVisible(page, true)
  await page.emulateMedia({ media: 'print' })
  await page.pdf({
    format: 'A4',
    path: info.outputPath('synthetic-provenance-appendix.pdf'),
  })
  await page.emulateMedia({ media: 'screen' })
  await expect(
    page.locator('.screen-encounter .report-document'),
  ).toContainText('Earlier answer linked to a superseded report entry')
  await openSection(page, 'Interview')
  await page
    .getByLabel('Your answer', { exact: true })
    .fill('I have an urgent concern now in this fictional case.')
  await page
    .getByLabel('I may be having a medical emergency right now.')
    .check()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await page.getByRole('button', { name: 'Review my history' }).click()
  await reviewAndAssess(page)
  const corrected = await grabReport(page)
  expect(
    corrected.warnings.some((w: { active: boolean }) => w.active),
  ).toBeTruthy()
  expect(corrected.assessments[0]).toEqual(first.assessments[0])
  expect(corrected.historyRevision).toBeGreaterThan(withdrawn.historyRevision)
  expect(corrected.confirmedRevision).toBe(corrected.historyRevision)
  expect(corrected.assessments).toHaveLength(first.assessments.length + 1)
  expect(corrected.assessments.at(-1).historyRevision).toBe(corrected.historyRevision)
  expect(corrected.currentAssessmentVersion).toBe(corrected.assessments.at(-1).version)
  expect(corrected.outdatedAssessmentVersions).toContain(first.assessments[0].version)
  for (const item of corrected.assessments.at(-1).items || []) {
    expect(item.supporting || []).not.toContain(retired)
    expect(item.conflicting || []).not.toContain(retired)
  }
  expect((await readPrevious()).status()).toBe(401)
  await page
    .getByRole('button', { name: 'Clinician brief', exact: true })
    .click()
  const brief = page.locator('.screen-encounter article.brief')
  await expect(brief).toContainText('Active urgent warning')
  await expect(brief).toContainText('My father had a blood clot')
  await expect(brief).toContainText('Open questions and conflicts')
  await page.emulateMedia({ media: 'print' })
  await expect(page.locator('.print-only article')).toHaveCount(1)
  await page.pdf({
    format: 'A4',
    path: info.outputPath('synthetic-corrected-urgent-brief.pdf'),
  })
  await page.emulateMedia({ media: 'screen' })
  await layoutFits(page)
  await remove(page)
})
test('Local evidence lookup supplies reference metadata and abstains without a match', async ({
  page,
}, info) => {
  await enter(page)
  await page
    .getByRole('navigation', { name: 'Workspace' })
    .getByRole('button', { name: 'Medical evidence', exact: true })
    .click()
  await page
    .getByRole('textbox', { name: 'Medical question', exact: true })
    .fill('common cold')
  await page.getByRole('button', { name: 'Search evidence' }).click()
  await page.getByRole('button', { name: 'Inspect citation' }).first().click()
  await expect(page.locator('.citation')).toContainText('MedlinePlus')
  await expect(page.locator('.citation')).toContainText('Applicability')
  const question = page.getByRole('textbox', { name: 'Medical question', exact: true })
  await question.fill('Can asthma cause wheezing?')
  await page.getByRole('button', { name: 'Search evidence' }).click()
  const answer = page.locator('.evidence-results')
  await expect(answer.locator('blockquote')).toContainText('Wheezing')
  await expect(answer).toContainText('judge its severity')
  await expect(answer).toContainText('asthma-symptoms')
  await answer.getByRole('button', { name: 'Inspect citation' }).click()
  await expect(page.locator('.citation')).toContainText('Wheezing')
  await layoutFits(page)
  await question.fill('common cold')
  await page.getByRole('button', { name: 'Search evidence' }).click()
  await page.getByRole('button', { name: 'Inspect citation' }).first().click()
  await expect(page.locator('.citation h3')).toHaveText('Common Cold')
  // Replacing the collection between an answer and inspection must also
  // remove the original excerpt. Never re-run the question automatically.
  await page.route('**/evidence/revision', async route => {
    const response=await route.fetch()
    const current=await response.json()
    expect(Object.keys(current).sort()).toEqual(['checked','corpusVersion'])
    await route.fulfill({response,json:{...current,corpusVersion:'replacement-library'}})
  },{times:1})
  await page.getByRole('button',{name:'Inspect citation'}).first().click()
  await expect(page.getByText(/active sources could not be verified/)).toBeVisible()
  await expect(page.locator('.citation, .evidence-results')).toHaveCount(0)
  // A delayed response for the other mode is also obsolete.
  let releaseLookup!:()=>void
  const heldLookup=new Promise<void>(resolve=>{releaseLookup=resolve})
  let startedLookup!:()=>void
  const hasLookup=new Promise<void>(resolve=>{startedLookup=resolve})
  await page.route('**/evidence/search',async route=>{
    const response=await route.fetch()
    startedLookup()
    await heldLookup
    await route.fulfill({response})
  },{times:1})
  await page.getByRole('button',{name:'Search evidence'}).click()
  await hasLookup
  try {
    await page.getByRole('radio',{name:'Browse passages'}).check()
  } finally {releaseLookup()}
  await expect(page.getByRole('button',{name:'Search evidence'})).toBeEnabled()
  await expect(page.locator('.citation, .evidence-results')).toHaveCount(0)
  await page.getByRole('radio',{name:'Medical question'}).check()
  await page
    .getByRole('textbox', { name: 'Medical question', exact: true })
    .fill('zzqxq unmapped-synthetic-context')
  await page.getByRole('button', { name: 'Search evidence' }).click()
  await expect(
    page.getByText('No supporting passage found', { exact: true }),
  ).toBeVisible()
  await page.getByRole('radio', { name: 'Browse passages' }).check()
  await page.getByRole('textbox', { name: 'Search terms' }).fill('cold')
  await page.getByRole('button', { name: 'Search evidence' }).click()
  await expect(
    page.getByRole('button', { name: 'Inspect citation' }).first(),
  ).toBeVisible()
  await page.getByRole('textbox',{name:'Search terms'}).fill('cystitis and dysuria')
  await page.getByRole('button',{name:'Search evidence'}).click()
  const results = page.locator('.evidence-results')
  await expect(results).toContainText('uti-symptoms')
  await results.getByText('How these passages were found').click()
  await expect(results.locator('.retrieval')).toContainText('curated topic and feature')
  await expect(results).toContainText('Source excerpt')
  await layoutFits(page)
  await results.screenshot({path:info.outputPath('retrieval.png')})
  await page.getByRole('radio',{name:'Medical question'}).check()
  await page.getByRole('textbox',{name:'Medical question'}).fill('Can sneezing cause runny nose?')
  await page.getByRole('button',{name:'Search evidence'}).click()
  await expect(page.getByText('No supporting passage found',{exact:true})).toBeVisible()
  await page.getByRole('textbox',{name:'Medical question'}).fill('Can hay fever cause sneezing?')
  await page.getByRole('button',{name:'Search evidence'}).click()
  await expect(results).toContainText('cannot establish a cause')
  await expect(page.locator('.research-comparison')).toHaveCount(0)
  await page.getByRole('textbox',{name:'Medical question'}).fill('cystitis and dysuria')
  await page.getByRole('button',{name:'Search evidence'}).click()
  await expect(page.getByText('No supporting passage found',{exact:true})).toBeVisible()
})

test('Returning user reviews a dated medication and groups two encounters into one episode', async ({
  page,
}, info) => {
  await enter(page)
  await configure(page, 'demo')
  const sourceId = await start(page),
    episode = 'Synthetic follow-up ' + randomUUID(),
    medication = 'Fictional study medication ' + info.project.name
  await page.getByRole('button', { name: 'Review history now' }).click()
  await page
    .getByRole('button', { name: 'Correct finding: Runny nose' })
    .click()
  await page
    .getByLabel('Corrected wording')
    .fill('I previously took a fictional study medication.')
  await page.getByLabel('Finding', { exact: true }).fill(medication)
  await page.getByRole('button', { name: 'Save correction' }).click()
  await confirmHistory(page)
  await page.getByRole('button', { name: 'Reconcile earlier history' }).click()
  await page
    .getByText('Group this visit into an episode', { exact: true })
    .click()
  await page.getByLabel('Episode name', { exact: true }).fill(episode)
  await page.getByRole('button', { name: 'Save episode' }).click()
  await expect(page.getByText('Current episode · ' + episode)).toBeVisible()
  const source = await (
    await page.request.get('/api/encounters/' + sourceId)
  ).json()
  await page.getByRole('button', { name: 'Pause and return' }).click()
  const id = await start(page, {
    concern: 'Synthetic follow-up visit ' + info.project.name,
    age: 35,
  })
  await openSection(page, 'History review')
  await page.getByRole('button', { name: 'Reconcile earlier history' }).click()
  await page
    .getByText('Group this visit into an episode', { exact: true })
    .click()
  await page
    .getByRole('combobox', { name: 'Episode action' })
    .selectOption('join')
  await page
    .getByRole('combobox', { name: 'Earlier episode' })
    .selectOption(sourceId)
  await page.getByRole('button', { name: 'Save episode' }).click()
  await expect(page.getByText('Current episode · ' + episode)).toBeVisible()
  const finding = page
    .locator('.timeline-entry .history-row')
    .filter({
      has: page.getByRole('heading', { name: medication, exact: true }),
    })
    .first()
  await finding.getByRole('button', { name: 'Reconcile this finding' }).click()
  await finding
    .getByRole('combobox', { name: 'History category' })
    .selectOption('medication')
  await finding
    .getByRole('combobox', { name: 'Current status' })
    .selectOption('no_longer_applies')
  await finding.getByLabel('Reconciliation date').fill('2026-11-21')
  const note = 'I am no longer taking the fictional study medication.'
  await finding.getByLabel('How does this apply now?').fill(note)
  await finding.getByRole('button', { name: 'Add to current history' }).click()
  await page.getByRole('button', { name: 'No, nothing new or worse' }).click()
  await expect(
    page.getByRole('button', { name: 'Confirm my history' }),
  ).toBeEnabled()
  await page.getByRole('button', { name: 'Confirm my history' }).click()
  const result = await grabReport(page)
  expect(result.id).toBe(id)
  expect(result.episodeId).toBe(source.episodeId)
  expect(
    result.facts.find(
      (f: { origin?: { note: string } }) => f.origin?.note === note,
    ).origin,
  ).toMatchObject({
    category: 'medication',
    reconciliationStatus: 'no_longer_applies',
    encounterId: sourceId,
    date: '2026-11-21',
  })
  expect(
    (await (await page.request.get('/api/encounters/' + sourceId)).json())
      .facts,
  ).toEqual(source.facts)
  await page
    .getByRole('navigation', { name: 'Workspace' })
    .getByRole('button', { name: 'Personal timeline' })
    .click()
  await page.getByLabel('Search timeline').fill(episode)
  await page
    .getByRole('combobox', { name: 'Show', exact: true })
    .selectOption('medication')
  const group = page
    .locator('.episode')
    .filter({ has: page.getByRole('heading', { name: episode, exact: true }) })
  await expect(group).toContainText('2 encounters in this episode')
  await expect(group).toContainText(note)
  await group.getByRole('button', { name: 'Open encounter' }).first().click()
  await remove(page)
  await page
    .getByRole('navigation', { name: 'Workspace' })
    .getByRole('button', { name: 'Personal timeline' })
    .click()
  await page.getByLabel('Search timeline').fill(episode)
  await group.getByRole('button', { name: 'Open encounter' }).click()
  await remove(page)
})

test('Throttled connection retains the draft and retries a committed answer exactly once', async ({
  page,
}, info) => {
  await enter(page)
  await configure(page, 'demo')
  const id = await start(page)
  const before = await (await page.request.get('/api/encounters/' + id)).json()
  const client = await page.context().newCDPSession(page)
  await client.send('Network.enable')
  await client.send('Network.emulateNetworkConditions', {
    offline: false,
    latency: 150,
    downloadThroughput: 16000,
    uploadThroughput: 8000,
    connectionType: 'cellular3g',
  })
  const url = '/api/encounters/' + id + '/actions'
  await page.route(
    '**' + url,
    async (route) => {
      const result = await route.fetch()
      expect(result.status()).toBe(200)
      await route.abort('connectionreset')
    },
    { times: 1 },
  )
  const begin = Date.now()
  await page.getByRole('button', { name: 'Yesterday', exact: true }).click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await expect(
    page.getByRole('alert').filter({ hasText: 'Reconnect, then retry' }),
  ).toBeVisible()
  await expect(page.getByRole('alert').filter({ hasText: 'checking what was saved' })).toBeVisible()
  await expect(
    page.getByRole('button', { name: 'Yesterday', exact: true }),
  ).toHaveAttribute('aria-pressed', 'true')
  await page.getByRole('button', { name: 'Save answer' }).click()
  await expect(
    page.getByRole('button', { name: 'After being outdoors', exact: true }),
  ).toBeVisible()
  const after = await (await page.request.get('/api/encounters/' + id)).json()
  expect(
    after.answers.filter((a: { text: string }) => a.text === 'Yesterday'),
  ).toHaveLength(1)
  expect(after.historyRevision).toBe(before.historyRevision + 1)
  await writeFile(
    info.outputPath('low-bandwidth.json'),
    JSON.stringify({
      configuredLatencyMs: 150,
      downloadBytesPerSecond: 16000,
      uploadBytesPerSecond: 8000,
      elapsedMs: Date.now() - begin,
      committedAnswers: 1,
      retries: 1,
    }),
  )
  await client.send('Network.emulateNetworkConditions', {
    offline: false,
    latency: 0,
    downloadThroughput: -1,
    uploadThroughput: -1,
  })
  await remove(page)
})

test('Regional equivalents preserve reported body measurements and leave ambiguous input untouched', () => {
  const us = {
      locale: 'en-US',
      units: 'us-customary',
      emergency: '',
      careDestination: '',
    },
    metric = { ...us, units: 'metric' },
    row = { name: 'Body weight', value: '70', units: 'kg' }
  expect(regionalMeasurement(row, us)).toBe(
    'Body weight ≈ 154.3 lb (rounded to 0.1 lb)',
  )
  expect(row.value).toBe('70')
  expect(
    regionalMeasurement(
      { name: 'Standing height', value: '64', units: 'in' },
      metric,
    ),
  ).toContain('162.6 cm')
  expect(
    regionalMeasurement(
      { name: 'Body temperature', value: '37.5', units: '°C' },
      us,
    ),
  ).toContain('99.5 °F')
  for (const fields of [
    { name: 'Urine creatinine' },
    { value: '<70' },
    { value: '65–70' },
    { units: 'mg/dL' },
    { name: 'Sample temperature' },
  ])
    expect(regionalMeasurement({ ...row, ...fields }, us)).toBe('')
  expect(regionalMeasurement(row, { ...us, units: 'as-reported' })).toBe('')
})

test('Mid-interview PDF review opens the exact printed page on demand and keeps reported units', async ({
  page,
  context,
}) => {
  const source = await context.newPage()
  await source.setContent(
    '<html><body><p style="break-after:page">Synthetic visit report, page one.</p><p>Body weight: 70 kg</p></body></html>',
  )
  const contents = await source.pdf({ format: 'A4' })
  await source.close()
  // Vary only the display preference; source, extraction and raster use the real QA server.
  await page.route('**/api/region', async (route) => {
    const response = await route.fetch()
    await route.fulfill({
      response,
      json: {
        ...(await response.json()),
        locale: 'en-US',
        units: 'us-customary',
        careDestination: 'Fictional regional care desk',
      },
    })
  })
  const rasterRequests: string[] = []
  page.on('request', (r) => {
    if (/\/documents\/[^/]+\/page\/\d+$/.test(new URL(r.url()).pathname))
      rasterRequests.push(r.url())
  })
  await enter(page)
  await configure(page, 'demo')
  await start(page)
  await openSection(page, 'Source reports')
  await page.getByLabel('Report file').setInputFiles({
    name: 'synthetic-vitals.pdf',
    mimeType: 'application/pdf',
    buffer: contents,
  })
  await page
    .getByRole('combobox', { name: 'Whose report is this?' })
    .selectOption('self')
  await page.getByRole('button', { name: 'Read report locally' }).click()
  const row = page
    .locator('.passage-card')
    .filter({ hasText: 'Body weight: 70 kg' })
  await expect(row).toContainText('Page 2')
  expect(rasterRequests).toHaveLength(0)
  await row.getByRole('button', { name: 'View original page' }).focus()
  await page.keyboard.press('Enter')
  const img = row.getByRole('img', {
    name: 'synthetic-vitals.pdf · original page 2',
  })
  await expect
    .poll(() => img.evaluate((el) => (el as HTMLImageElement).naturalWidth))
    .toBeGreaterThan(200)
  expect(rasterRequests[0]).toMatch(/\/page\/2$/)
  await row.getByRole('button', { name: 'Enlarge page' }).focus()
  await page.keyboard.press('Enter')
  await expect(
    row.getByRole('button', { name: 'Fit page to width' }),
  ).toHaveAttribute('aria-pressed', 'true')
  await row.getByRole('button', { name: 'Close original page' }).click()
  await expect(img).toHaveCount(0)
  await row.getByRole('button', { name: 'Review entry' }).click()
  await row.getByLabel('I’m unsure of this transcription').uncheck()
  await row.getByRole('button', { name: 'Confirm transcription' }).click()
  await expect(row).toContainText('Body weight ≈ 154.3 lb')
  await expect(row).toContainText('Body weight: 70 kg')
  await page.getByRole('button', { name: 'Browse original pages' }).click()
  await page.getByLabel('Page number', { exact: true }).fill('2')
  await page.getByRole('button', { name: 'Show page', exact: true }).click()
  await expect
    .poll(() =>
      page
        .getByRole('img', { name: 'synthetic-vitals.pdf · original page 2' })
        .evaluate((el) => (el as HTMLImageElement).naturalHeight),
    )
    .toBeGreaterThan(200)
  await grabReport(page)
  await page
    .getByRole('button', { name: 'Clinician brief', exact: true })
    .click()
  await expect(page.locator('.screen-encounter article.brief')).toContainText(
    'Fictional regional care desk',
  )
  await expect(page.locator('.screen-encounter article.brief')).toContainText(
    'Body weight ≈ 154.3 lb',
  )
  await remove(page)
})

test('Model guidance is present before JavaScript and remains visible during loading, setup and expanded notice', async ({
  page,
  browser,
  baseURL,
}, info) => {
  const plain = await browser.newContext({
    javaScriptEnabled: false,
    viewport: info.project.use.viewport,
  })
  try {
    const startup = await plain.newPage()
    await startup.goto(baseURL!)
    await expect(
      startup.getByRole('note', { name: 'Model guidance' }),
    ).toHaveText(guidance)
    await expect(startup.locator('#preview-notice')).toContainText('a ctlplne studio product')
    await startup.goto(new URL('/privacy.html', baseURL).href)
    await expect(startup.getByRole('heading', {name: 'Where your healthctl data goes'})).toBeVisible()
  } finally {
    await plain.close()
  }
  let release!: () => void
  const gate = new Promise<void>((r) => {
    release = r
  })
  await page.route(
    '**/api/session',
    async (route) => {
      const response = await route.fetch()
      await gate
      await route.fulfill({
        response,
        json: {
          ...(await response.json()),
          authenticated: false,
          setupRequired: true,
        },
      })
    },
    { times: 1 },
  )
  const notice = await page.request.get('/use-notice.html')
  expect(notice.ok()).toBe(true)
  const terms = await notice.text()
  expect(terms).toContain('Warranty and limits of liability')
  expect(terms).toContain('did not vary history completeness')
  expect(terms).toContain('href="/license.txt"')
  expect(await (await page.request.get('/license.txt')).text()).toContain('Business Source License 1.1')
  await page.goto('/')
  await expect(
    page.getByText('Opening your workspace…', { exact: true }),
  ).toBeVisible()
  await guidanceVisible(page)
  release()
  await expect(
    page.getByRole('button', { name: 'Create owner account' }),
  ).toBeVisible()
  await guidanceVisible(page, true)
  await enter(page)
  const session = await (await page.request.get('/api/session')).json()
  expect(session.modelGuidance).toBe(guidance)
  await page.getByRole('button', { name: 'Experimental · Unreviewed' }).click()
  await expect(page.getByRole('button', { name: 'Close notice' })).toBeVisible()
  await guidanceVisible(page, true)
  for (const name of [
    'Personal timeline',
    'Medical evidence',
    'Encounter journal',
  ]) {
    await page
      .getByRole('navigation', { name: 'Workspace' })
      .getByRole('button', { name, exact: true })
      .click()
    await guidanceVisible(page, true)
  }
})

test('A user adds medicine in their own words, resumes at allergies and flags an emergency without answering it', async ({
  page,
}, info) => {
  const concern =
    'Synthetic interview about a change ' +
    info.project.name +
    ' ' +
    randomUUID()
  const medicine = 'I take the fictional blue tablet with breakfast.'
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await start(page, { concern, age: 42 })
  await expect(
    page.getByRole('button', { name: 'Yesterday', exact: true }),
  ).toHaveCount(0)
  await page.getByRole('button', { name: 'Show answer choices' }).click()
  await page.getByRole('button', { name: 'Yesterday', exact: true }).click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await page
    .getByRole('button', { name: 'Add a medicine or supplement' })
    .click()
  await expect(page.getByRole('group', { name: 'Entry 1' })).toBeVisible()
  await page.getByRole('button', { name: 'Use my own words instead' }).click()
  const input = page.getByRole('textbox', { name: 'Your answer', exact: true })
  await expect(input).toBeFocused()
  await input.fill(medicine)
  await page.getByRole('button', { name: 'Save answer' }).click()
  const allergy = page.getByRole('heading', {
    name: 'What allergies do you know you have?',
  })
  await expect(allergy).toBeVisible()
  await page.getByRole('button', { name: 'Pause and return' }).click()
  await page.reload()
  await page.getByRole('button', { name: new RegExp(concern) }).click()
  await expect(allergy).toBeVisible()
  await page
    .getByLabel('I may be having a medical emergency right now.')
    .check()
  await page.getByRole('button', { name: 'Save emergency warning' }).click()
  await expect(
    page.getByRole('heading', { name: 'Routine questions are paused' }),
  ).toBeVisible()
  const exported = await grabReport(page)
  expect(exported.answers).toContainEqual(
    expect.objectContaining({
      text: medicine,
      disposition: 'provided',
      active: true,
    }),
  )
  expect(
    exported.answers.some((a: { question: string }) =>
      a.question.includes('What allergies'),
    ),
  ).toBe(false)
  expect(exported.warnings.some((w: { active: boolean }) => w.active)).toBe(
    true,
  )
  await remove(page)
})

test('A full interview asks the wider background, reads family answers as relatives and records ticked symptoms', async ({
  page,
}, info) => {
  const concern = 'Synthetic interview about a change ' + info.project.name + ' ' + randomUUID()
  const family = 'My mother has diabetes and had a stroke.'
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await start(page, { concern, age: 42 })
  await page.getByRole('button', { name: 'Show answer choices' }).click()
  await page.getByRole('button', { name: 'Yesterday', exact: true }).click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  const section = page.locator('.section-label')
  const pick = async (question: string, answer: string) => {
    await expect(page.getByRole('heading', { name: question, exact: true })).toBeVisible()
    await page.getByRole('button', { name: answer, exact: true }).click()
    await page.getByRole('button', { name: 'Save answer' }).click()
  }
  // Medicines are entered with separate fields for each entry.
  await expect(page.getByRole('heading', { name: 'What medicines or supplements do you take?', exact: true })).toBeVisible()
  await expect(section).toHaveText('Background · Medicines and allergies (1 of 14)')
  await page.getByRole('button', { name: 'Add a medicine or supplement' }).click()
  const saveAnswer = page.getByRole('button', { name: 'Save answer' })
  await expect(saveAnswer).toBeDisabled()
  const first = page.getByRole('group', { name: 'Entry 1' })
  await first.getByRole('textbox', { name: /^Dose/ }).fill('500 mg')
  await expect(saveAnswer).toBeDisabled()
  await first.getByLabel('Name').fill('Fictional blue tablet')
  await first.getByLabel('How often').fill('twice a day')
  await first.getByLabel('Missed doses').fill('about once a week')
  await page.getByRole('button', { name: 'Add another' }).click()
  await page.getByRole('group', { name: 'Entry 2' }).getByLabel('Name').fill('Fictional vitamin')
  await layoutFits(page)
  await saveAnswer.click()
  await pick('What allergies do you know you have?', 'Not sure')
  await pick('What ongoing health conditions do you have?', 'Not applicable')
  await pick('What operations have you had in the past?', 'Skip this question')
  // The topics a full interview adds, each with its section and position.
  await expect(section).toHaveText('Background · Past health (5 of 14)')
  await pick('Have you ever stayed in hospital overnight, and what for?', 'I have never stayed in hospital overnight.')
  await pick('What traditional, herbal or home remedies do you use?', 'Skip this question')
  await expect(page.getByRole('heading', { name: 'What health conditions run in your close family?', exact: true })).toBeVisible()
  await expect(section).toHaveText('Background · Family (7 of 14)')
  await page.getByRole('button', { name: 'Add a family condition' }).click()
  await page.getByRole('textbox', { name: 'Your answer', exact: true }).fill(family)
  await page.getByRole('button', { name: 'Save answer' }).click()
  await pick('Do you smoke or chew tobacco, or did you in the past?', 'I have never used tobacco.')
  await pick('How much alcohol do you drink in a typical week?', 'Not sure')
  await pick('What work do you do, or what did you do most recently?', 'Skip this question')
  await pick('Which vaccinations have you had as an adult?', 'I have had no vaccinations as an adult.')
  await pick('How would you describe what you usually eat?', 'Skip this question')
  await pick('How have you been sleeping?', 'I sleep well.')
  // Periods and pregnancy are asked only after the user says they apply.
  await expect(section).toHaveText('Background · Periods and pregnancy (14 of 14)')
  await pick('Do questions about periods and pregnancy apply to you?', 'Yes, they apply to me')
  await expect(section).toHaveText('Background · Periods and pregnancy (15 of 17)')
  await pick('When did your last period start, and are your periods regular?', 'I no longer have periods.')
  await pick('How many times have you been pregnant, and how many births have you had?', 'I have never been pregnant.')
  await pick('Could you be pregnant now?', 'No, I could not be pregnant.')
  // The review of systems: tick boxes, one body system at a time.
  const systems = page.getByRole('heading', { name: 'In the past month, have you had any of these? Tick all that apply.', exact: true })
  const tick = (name: string) => page.getByRole('button', { name, exact: true })
  const save = async (label: string) => {
    await expect(section).toHaveText(label)
    await page.getByRole('button', { name: 'Save answer' }).click()
  }
  await expect(systems).toBeVisible()
  await expect(section).toHaveText('Other symptoms · General (1 of 8)')
  await expect(page.getByLabel('Your answer', { exact: true })).toHaveCount(0)
  await tick('Night sweats').click()
  await tick('Fever').click()
  await expect(tick('Fever')).toHaveAttribute('aria-pressed', 'true')
  await expect(tick('Night sweats')).toHaveAttribute('aria-pressed', 'true')
  await save('Other symptoms · General (1 of 8)')
  await expect(section).toHaveText('Other symptoms · Head, eyes, ears, nose and throat (2 of 8)')
  await tick('None of these').click()
  await save('Other symptoms · Head, eyes, ears, nose and throat (2 of 8)')
  // "None of these" clears other ticks, and a new tick clears it.
  await expect(section).toHaveText('Other symptoms · Chest and heart (3 of 8)')
  await tick('Cough').click()
  await tick('None of these').click()
  await expect(tick('Cough')).toHaveAttribute('aria-pressed', 'false')
  await tick('Palpitations').click()
  await expect(tick('None of these')).toHaveAttribute('aria-pressed', 'false')
  await save('Other symptoms · Chest and heart (3 of 8)')
  for (const label of [
    'Other symptoms · Stomach and bowels (4 of 8)',
    'Other symptoms · Urinary (5 of 8)',
    'Other symptoms · Muscles, joints and skin (6 of 8)',
    'Other symptoms · Nerves (7 of 8)',
    'Other symptoms · Mood and sleep (8 of 8)',
  ]) {
    await expect(section).toHaveText(label)
    await tick('None of these').click()
    await save(label)
  }
  await page.getByRole('button', { name: 'Review my history' }).click()
  await expect(page.getByRole('heading', { name: 'A quick safety check' })).toBeVisible()
  // The review shows the app's count: every background topic and body system
  // was asked, and this concern has no checklist of its own.
  const count = page.getByRole('region', { name: 'How complete this history is' })
  await expect(count).toContainText('The app has no checklist for this kind of concern')
  await expect(count.getByRole('row', { name: /Other symptoms 8 of 8 0 0/ })).toBeVisible()
  await expect(count.getByRole('row', { name: /Background 11 of 17 6 0/ })).toBeVisible()
  await layoutFits(page)
  const exported = await grabReport(page)
  expect(exported.completeness).toMatchObject({ expected: 25, answered: 19, declined: 6, notAsked: 0, noChecklist: true, full: true })
  type F = { concept: string; status: string; subject: string; active: boolean; quote: string }
  const facts = (exported.facts as F[]).filter((f) => f.active)
  for (const concept of ['Fever', 'Night sweats', 'Palpitations'])
    expect(facts).toContainEqual(expect.objectContaining({ concept, status: 'reported_present', subject: 'self', quote: concept }))
  expect(facts.some((f) => f.concept === 'Cough')).toBe(false)
  expect(facts).toContainEqual(expect.objectContaining({ concept: 'Fictional blue tablet · dose: 500 mg · how often: twice a day · missed doses: about once a week', status: 'reported_present' }))
  expect(facts).toContainEqual(expect.objectContaining({ concept: 'Fictional vitamin', status: 'reported_present' }))
  expect(exported.answers).toContainEqual(expect.objectContaining({ entries: [{ name: 'Fictional blue tablet', dose: '500 mg', how_often: 'twice a day', missed: 'about once a week' }, { name: 'Fictional vitamin' }] }))
  expect(facts).toContainEqual(expect.objectContaining({ status: 'explicitly_denied', concept: 'Urinary: none of pain when passing urine, passing urine more often, blood in the urine, trouble starting or stopping the flow' }))
  expect(facts).toContainEqual(expect.objectContaining({ concept: 'Past hospital stays', status: 'explicitly_denied', subject: 'self' }))
  // The relative's stroke is kept as the user wrote it and warns about nobody.
  expect(exported.answers).toContainEqual(expect.objectContaining({ text: family, disposition: 'provided', active: true }))
  expect(exported.warnings.some((w: { active: boolean }) => w.active)).toBe(false)
  expect(facts.some((f) => f.subject === 'self' && /stroke|diabetes/i.test(f.concept + f.quote))).toBe(false)
  await remove(page)
})
test('A relative answering in the first person can clarify the original statement without losing it', async ({ page }, info) => {
  const concern = 'I have noticed a synthetic change.'
  const corrected = 'She has noticed a synthetic change.'
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await start(page, { concern, age: 64, answeredBy: 'sister', checkSpeaker: true })
  await page.getByRole('button', { name: 'Review history now' }).click()
  const note = page.getByRole('note', { name: 'Check who the answers describe' })
  await expect(note).toContainText('Details may be missing')
  await note.getByRole('link', { name: 'Go to the first answer to check' }).click()
  const row = page.locator('.history-row').filter({ hasText: concern })
  await expect(row).toBeFocused()
  await expect(row).toContainText('Answered by the person’s sister')
  await layoutFits(page)
  await row.screenshot({path:info.outputPath('carer-question.png')})
  const comparison = page.locator('.answer-links')
  await comparison.locator('summary').focus()
  await page.keyboard.press('Enter')
  await expect(comparison).toContainText('Answered by the person’s sister')
  await expect(comparison).toContainText(concern)
  await expect(comparison).toContainText('No current finding links to this answer.')
  await layoutFits(page)
  await accessible(page, 'compare carer answer with findings')
  await comparison.screenshot({path:info.outputPath('compare-carer.png')})
  await comparison.getByRole('link', { name: 'Go to answer a1' }).click()
  await expect(row).toBeFocused()
  const before = await grabReport(page)
  const original = before.answers.find((a: { text: string }) => a.text === concern)
  expect(before.attributionCheck.answerIds).toEqual([original.id])
  await expect(page.getByText('Check who this answer describes').first()).toBeVisible()
  await page.getByRole('navigation', { name: 'Encounter sections' }).getByRole('button', { name: 'History review', exact: true }).click()
  await row.getByRole('button', { name: 'Clarify this answer' }).click()
  const editor = page.getByLabel('Corrected answer')
  await expect(editor).toHaveValue(concern)
  await editor.fill(corrected)
  await page.getByRole('button', { name: 'Save correction' }).click()
  await expect(page.getByRole('heading', { name: corrected, exact: true })).toBeVisible()
  await page.getByRole('navigation', { name: 'Encounter sections' }).getByRole('button', { name: 'History review', exact: true }).click()
  await expect(page.getByRole('heading', { name: 'Reported answers' })).toBeVisible()
  await expect(note).toHaveCount(0)
  await comparison.locator('summary').click()
  await expect(comparison).toContainText(corrected)
  await expect(comparison).not.toContainText(concern)
  await comparison.locator('summary').click()
  await page.getByText('Earlier wording (1)', { exact:true }).click()
  await expect(page.locator('.history-row blockquote').filter({ hasText: concern })).toBeVisible()
  await layoutFits(page)
  const after = await grabReport(page)
  expect(after.attributionCheck).toBeUndefined()
  expect(after.answers).toContainEqual(expect.objectContaining({id:original.id, active:false, text:concern, by:'sister'}))
  expect(after.answers).toContainEqual(expect.objectContaining({supersedes:original.id, active:true, text:corrected, by:'sister'}))
  await remove(page)
})
test('A relative answering for the patient is told so and recorded as the source of every answer', async ({ page }, info) => {
  const concern = 'She has had a synthetic change ' + info.project.name + ' ' + randomUUID()
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await start(page, { concern, age: 71, answeredBy: 'daughter' })
  await expect(page.getByRole('note').filter({ hasText: 'You are answering for this person as their daughter' })).toBeVisible()
  await page.getByRole('button', { name: 'Show answer choices' }).click()
  await page.getByRole('button', { name: 'Yesterday', exact: true }).click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await page.getByRole('button', { name: 'Add a medicine or supplement' }).click()
  await page.getByRole('group', { name: 'Entry 1' }).getByLabel('Name').fill('Fictional heart tablet')
  await page.getByRole('button', { name: 'Save answer' }).click()
  await expect(page.getByRole('heading', { name: 'What allergies do you know you have?' })).toBeVisible()
  await layoutFits(page)
  const exported = await grabReport(page)
  expect(exported.answeredBy).toBe('daughter')
  expect(exported.answers.filter((a: { kind: string; by?: string }) => a.kind !== 'screen').every((a: { by?: string }) => a.by === 'daughter')).toBe(true)
  expect(exported.facts).toContainEqual(expect.objectContaining({ concept: 'Fictional heart tablet', sourceType: 'witness_observation' }))
  await expect(page.getByText('The person’s daughter supplied these answers on their behalf.').first()).toBeVisible()
  await remove(page)
})
test('A checklist concern shows its safety and related-symptom questions and counts what was not asked', async ({ page }, info) => {
  const concern = 'I have had a headache since yesterday. Synthetic ' + info.project.name + ' ' + randomUUID()
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await start(page, { concern, age: 44 })
  // Stopping early leaves the app's own questions listed, not hidden.
  await page.getByRole('button', { name: 'Review history now' }).click()
  const count = page.getByRole('region', { name: 'How complete this history is' })
  await expect(count.getByRole('row', { name: /Safety questions 0 of 2 0 2/ })).toBeVisible()
  await expect(count.getByRole('row', { name: /Related symptoms 0 of 5 0 5/ })).toBeVisible()
  await count.getByText('What is still open').click()
  await expect(count.getByText('Not asked: Do you feel sick or vomit with the headache?')).toBeVisible()
  // A safety question can be answered from the review; a no keeps the review open.
  const safety = page.getByRole('group', { name: 'Did this headache come on suddenly and severely, reaching its worst within about a minute?' })
  await safety.getByRole('button', { name: 'No', exact: true }).click()
  await expect(count.getByRole('row', { name: /Safety questions 1 of 2 0 1/ })).toBeVisible()
  await layoutFits(page)
  // Going back to the interview, the app asks its own questions in order and
  // labels the related-symptom ones.
  await page.getByRole('button', { name: 'Continue the interview' }).click()
  const section = page.locator('.section-label')
  for (let i = 0; i < 40 && !(await section.filter({ hasText: 'Related symptoms' }).count()); i++) {
    await expect(page.getByRole('button', { name: 'Save answer' })).toBeVisible()
    const no = page.getByRole('button', { name: 'No', exact: true })
    if (await no.count()) await no.click()
    else await page.getByRole('button', { name: 'Not sure', exact: true }).click()
    const before = await page.locator('#current-question').textContent()
    await page.getByRole('button', { name: 'Save answer' }).click()
    await expect(page.locator('#current-question')).not.toHaveText(before || '')
  }
  await expect(section).toHaveText('Related symptoms')
  await expect(page.getByRole('heading', { name: 'Do you feel sick or vomit with the headache?', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Yes', exact: true }).click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await expect(page.getByRole('heading', { name: 'Does light or noise bother you more than usual during the headache?', exact: true })).toBeVisible()
  const exported = await grabReport(page)
  expect(exported.facts).toContainEqual(expect.objectContaining({ concept: 'Nausea or vomiting with headache', status: 'reported_present', active: true }))
  expect(exported.warnings.some((w: { active: boolean }) => w.active)).toBe(false)
  await remove(page)
})
async function clinicSignIn(page: Page, username: string, secret: string, heading: string) {
  await page.goto('/')
  await page.getByLabel('Username', { exact: true }).fill(username)
  await page.getByLabel('Password', { exact: true }).fill(secret)
  await page.getByRole('button', { name: 'Sign in', exact: true }).click()
  await expect(page.getByRole('heading', { name: heading, exact: true })).toBeVisible()
}
test('Clinic mode: the front desk starts a visit, the visit user fills it in on the handed-over device, and a clinician reads it', async ({
  page,
  browser,
}, info) => {
  const tag = randomUUID().slice(0, 8)
  const desk = 'synthetic-desk-' + tag,
    doctor = 'synthetic-doctor-' + tag,
    patientName = 'Fictional April ' + tag,
    concern = 'Synthetic clinic visit about a change ' + tag
  // Generated for this run only; these accounts exist only in the QA installation.
  const secret = 'Synthetic-' + randomUUID()
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await page.getByText('Privacy requests and incidents', { exact: true }).click()
  await page.getByRole('button', { name: 'Open register' }).click()
  const mail = 'office-' + tag + '@example.test'
  await page.getByLabel('Public office email').fill(mail)
  await page.getByRole('button', { name: 'Save privacy contact' }).click()
  await expect(page.getByRole('button', { name: 'Save privacy contact' })).toBeDisabled()
  await page.getByLabel('Request type').selectOption('incident')
  await page.getByRole('button', { name: 'Record request locally' }).click()
  const reference = await page.locator('p[role="status"] strong.wrap').innerText()
  const incident = page.getByRole('article').filter({ hasText: reference })
  await incident.getByLabel(/I contained the incident/).check()
  await incident.getByRole('button', { name: /Record as contained/i }).click()
  await expect(incident.getByLabel(/I checked policy/)).toBeVisible()
  await layoutFits(page)
  await page.getByText('Privacy requests and incidents', { exact: true }).click()
  await page.goto('/clinic')
  await expect(page.getByRole('heading', { name: 'Clinic', exact: true })).toBeVisible()
  const accounts = page.getByRole('region', { name: 'Staff and clinician accounts' })
  for (const [shown, username, kind] of [
    ['Desk ' + tag, desk, 'Front desk'],
    ['Dr ' + tag, doctor, 'Clinician'],
    ['Cover ' + tag, 'cover-'+tag, 'Clinician'],
  ]) {
    await accounts.getByLabel('Name shown').fill(shown)
    await accounts.getByLabel('Username').fill(username)
    await accounts.getByLabel('Password (at least 12 characters)').fill(secret)
    await accounts.getByLabel('Kind of account').selectOption({ label: kind })
    await accounts.getByRole('button', { name: 'Add account' }).click()
    await expect(accounts.getByText(shown + ' · ' + username + ' · ' + kind)).toBeVisible()
  }
  await layoutFits(page)
  await page.getByRole('button', { name: 'Sign out' }).click()

  // Wait for the sign-out redirect to commit before navigating on the same tab.
  await expect(page.getByRole('button', { name:'Sign in', exact:true })).toBeVisible()
  expect((await page.request.get('/api/clinic/day')).status()).toBe(401)
  // The front desk sees its own screens and nothing of the owner's.
  await clinicSignIn(page, desk, secret, 'Front desk')
  await expect(page.getByRole('heading', { name: 'Visits for the day' })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Staff and clinician accounts' })).toHaveCount(0)
  for (const path of ['/api/encounters', '/api/settings', '/api/clinic/accounts', '/api/clinic/audit'])
    expect((await page.request.get(path)).status()).toBe(403)
  const front = page.getByRole('region', { name: 'Front desk' })
  await front.getByLabel('Assigned clinician for the next visit').selectOption({label:'Dr '+tag})
  await front.getByLabel('Person’s name').fill(patientName)
  await front.getByLabel('Hospital record number (optional)').fill('SYN-' + tag)
  await front.getByLabel('Year of birth (optional)').fill('1984')
  await front.getByLabel('ABHA number or address (optional)').fill('91 7171 1611 7181')
  await front.getByRole('button', { name: 'Register and start visit' }).click()
  await expect(front.getByText('Visit link for ' + patientName)).toBeVisible()
  const link = (await front.locator('.visit-link').textContent())!
  expect(link).toMatch(/\/visit#[0-9a-f]{64}$/)
  const row = page.getByRole('row', { name: new RegExp(patientName) })
  await expect(row).toContainText('Not started')
  await layoutFits(page)

  // Starting on this device hands over the patient session only.
  await front.getByRole('link', { name: 'Start on this device' }).click()
  await expect(page.getByRole('heading', { name: 'Before your visit' })).toBeVisible()
  await expect(page.getByText(patientName, { exact: true })).toBeVisible()
  expect(page.url()).not.toContain('#')
  expect((await page.request.get('/api/clinic/day')).status()).toBe(403)
  expect((await page.request.get('/api/encounters')).status()).toBe(403)
  expect((await page.request.get('/api/installation/requests')).status()).toBe(403)
  const privacy = page.getByText('Privacy, corrections and incident reporting', { exact: true })
  await privacy.click()
  await expect(page.getByText(mail, { exact: false })).toBeVisible()
  await page.getByLabel('Request type').selectOption('correction')
  await page.getByRole('button', { name: 'Record request locally' }).click()
  await expect(page.locator('p[role="status"] strong.wrap')).toHaveText(/^[a-f0-9]{24}$/)
  await layoutFits(page)
  await privacy.click()
  await expect(page.getByLabel('Person’s age in years')).toHaveValue(String(new Date().getFullYear() - 1984))
  await page.getByLabel('What is the main reason for today’s visit?').fill(concern)
  const carerField = page.getByLabel(/If you are answering for someone else/)
  await carerField.fill('Fictional sibling')
  await expect(page.getByRole('note', {name:'Writing for someone else'})).toBeVisible()
  await carerField.fill('')
  await expect(page.getByRole('note', {name:'Writing for someone else'})).toHaveCount(0)
  await expect(page.getByLabel('What is the main reason for today’s visit?')).toHaveValue(concern)
  await page.getByRole('group', { name: 'Is the concern related to pregnancy?' }).getByLabel('No', { exact: true }).check()
  await page.getByRole('group', { name: 'Are you reporting a possible emergency right now?' }).getByLabel('No', { exact: true }).check()
  // The clinic's own notice says who can read the answers and where they go.
  const uses = page.getByRole('region', { name: 'How this clinic uses your answers' })
  await expect(uses.getByRole('listitem')).toHaveCount(6)
  await expect(uses).toContainText('Clinicians at this clinic can read your answers.')
  await expect(uses).toContainText('To see, correct or delete what is kept')
  await expect(page.getByRole('button', { name: 'Start my history' })).toBeDisabled()
  await page.getByLabel('I have read both notices above and agree to continue.').check()
  await layoutFits(page)
  await page.getByRole('button', { name: 'Start my history' }).click()
  await expect(page.getByRole('heading', { name: 'Encounter record' })).toBeVisible()
  // A patient has the interview and the review, and none of the owner's tools.
  const sections = page.getByRole('navigation', { name: 'Encounter sections' }).getByRole('button')
  await expect(sections).toHaveCount(2)
  await expect(page.getByText('Manage encounter')).toBeHidden()
  await page.getByRole('button', { name: 'Show answer choices' }).click()
  await page.getByRole('button', { name: 'Yesterday', exact: true }).click()
  await page.getByRole('button', { name: 'Save answer' }).click()
  await expect(page.getByRole('heading', { name: 'What medicines or supplements do you take?', exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Review history now' }).click()
  await confirmHistory(page)
  await expect(page.getByRole('heading', { name: 'Thank you. Your history is saved.' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Suggest topics' })).toHaveCount(0)
  await layoutFits(page)

  // Leave the shared tablet only after server sign-out, including when its
  // reply is lost. A second tab must conceal the original history as well.
  const secondTab = await page.context().newPage()
  await secondTab.goto('/visit')
  await expect(secondTab.getByText(concern).first()).toBeVisible()
  await page.bringToFront()
  const finish = page.getByRole('button', { name:'Finish and sign out' })
  await finish.click()
  await page.getByRole('button',{name:'Stay in visit'}).click()
  await expect(page.getByText(concern).first()).toBeVisible()
  await finish.click()
  await page.route('**/api/logout', route => route.abort(), {times:1})
  await page.getByRole('button',{name:'Sign out now'}).click()
  await expect(page.getByRole('heading',{name:'Sign-out unconfirmed'})).toBeVisible()
  await expect(page.getByText(concern)).toHaveCount(0)
  expect((await page.request.get('/api/visit')).status()).toBe(200)
  await page.route('**/api/logout', async route => {
    expect((await route.fetch()).status()).toBe(200)
    await route.abort()
  }, {times:1})
  await page.getByRole('button',{name:'Retry sign-out'}).click()
  await expect(page.getByRole('heading',{name:'Sign-out unconfirmed'})).toBeVisible()
  expect((await page.request.get('/api/visit')).status()).toBe(401)
  await page.getByRole('button',{name:'Retry sign-out'}).click()
  await expect(page.getByRole('heading',{name:'Signed out of this visit'})).toBeVisible()
  await layoutFits(page)
  await accessible(page,'completed visit sign out')
  await page.screenshot({path:info.outputPath('visit-closed.png'),fullPage:true})
  await secondTab.bringToFront()
  await expect(secondTab.getByRole('heading',{name:'Signed out of this visit'})).toBeVisible()
  await expect(secondTab.getByText(concern)).toHaveCount(0)
  await secondTab.close()
  await page.reload()
  await expect(page.getByRole('heading',{name:'This visit link is not open'})).toBeVisible()
  await page.goto('/')
  await page.goto(link)
  await expect(page.getByRole('heading',{name:'Thank you. Your history is saved.'})).toBeVisible()
  await expect(page.getByText(concern).first()).toBeVisible()
  expect((await page.request.get('/api/clinic/day')).status()).toBe(403)

  // The clinician signs in on another device, reads the history and cannot change it.
  const other = await browser.newContext()
  const clinic = await other.newPage()
  await clinicSignIn(clinic, doctor, secret, 'Clinic')
  await expect(clinic.getByRole('heading', { name: 'Histories for the day' })).toBeVisible()
  await expect(clinic.getByRole('heading', { name: 'Front desk' })).toHaveCount(0)
  const visit = clinic.getByRole('row', { name: new RegExp(patientName) })
  await expect(visit).toContainText('Confirmed by the visit user')
  await expect(visit).toContainText('expected items covered')
  await expect(visit).toContainText('None shown')
  // Exercise a mixed set of saved notice states only in this clinician's
  // rendered row. The underlying record and the next fetch stay unchanged.
  const refreshDay = clinic.getByRole('region', { name: 'Histories for the day' }).getByRole('button', { name: 'Refresh', exact: true })
  const initialSize = clinic.viewportSize()!
  await clinic.route('**/api/clinic/day?*', async route => {
    const response = await route.fetch()
    const data = await response.json()
    const target = data.visits.find((v: { patient: { name: string } }) => v.patient.name === patientName)
    target.warnings = [
      { active: false, message: 'Past wording' },
      { active: true, level: 'check', rule: 'unread_language', message: 'Language wording' },
      { active: true, level: 'check', message: 'Prompt wording' },
      { active: true, message: 'Urgent wording' },
    ]
    await route.fulfill({ response, json: data })
  })
  await refreshDay.click()
  await expect(visit).toContainText('1 urgent warning · 1 prompt check · 1 language notice · 1 earlier warning')
  await expect(visit).not.toContainText('wording')
  await clinic.setViewportSize(page.viewportSize()!)
  await layoutFits(clinic)
  await accessible(clinic, 'clinic notice counts')
  await visit.screenshot({path:info.outputPath('clinic-notices.png')})
  await clinic.unroute('**/api/clinic/day?*')
  await clinic.setViewportSize(initialSize)
  await refreshDay.click()
  await expect(visit).toContainText('None shown')
  await visit.getByRole('button', { name: 'Open history for ' + patientName }).click()
  await expect(clinic.getByRole('heading', { name: 'History for ' + patientName })).toBeVisible()
  await expect(clinic.getByText('Read only.')).toBeVisible()
  await expect(clinic.getByText(concern).first()).toBeVisible()
  await expect(clinic.getByRole('button', { name: 'Save answer' })).toHaveCount(0)
  await layoutFits(clinic)
  const session = await (await clinic.request.get('/api/session')).json()
  const day = await (await clinic.request.get('/api/clinic/day')).json()
  const id = day.visits.find((v: { patient: { name: string } }) => v.patient.name === patientName).encounterId
  const history = await (await clinic.request.get('/api/encounters/' + id)).json()
  // The ABDM record carries the registered patient's identifiers with the history.
  await expect(clinic.getByRole('button', { name: 'Download ABDM record' })).toBeVisible()
  const abdm = await (await clinic.request.get('/api/encounters/' + id + '/abdm')).json()
  expect(abdm.type).toBe('document')
  expect(abdm.entry[0].resource.meta.profile[0]).toContain('OPConsultRecord')
  expect(JSON.stringify(abdm.entry[1].resource.identifier)).toContain('91-7171-1611-7181')
  const change = await clinic.request.post('/api/encounters/' + id + '/actions', {
    headers: { 'X-CSRF-Token': session.csrf },
    data: { action: 'review', revision: history.revision, requestId: randomUUID() },
  })
  expect(change.status()).toBe(403)
  expect((await clinic.request.get('/api/encounters')).status()).toBe(403)
  // Request, preview and authorize a separate personal record in three
  // independent browser contexts. Neither record becomes part of the other.
  const requestPanel = page.locator('.practice-brief')
  await requestPanel.locator('summary').click()
  const issue = requestPanel.getByRole('button',{name:'Create private reference'})
  await expect(issue).toBeDisabled()
  await requestPanel.getByRole('checkbox').check()
  await issue.click()
  const privateCode = await requestPanel.getByLabel('Private reference for Dr ' + tag).inputValue()
  expect(privateCode).toHaveLength(32)
  await layoutFits(page)
  await requestPanel.locator('summary').click()
  await expect(requestPanel.getByLabel('Private reference for Dr ' + tag)).toHaveCount(0)
  const third = await browser.newContext({viewport:page.viewportSize()})
  const admin = await third.newPage()
  await enter(admin)
  const ownConcern='Separate fictional history ' + tag
  const ownID=await start(admin,{concern:ownConcern,age:new Date().getFullYear()-1984,urgent:true})
  await admin.getByRole('button',{name:'Review my history'}).click()
  await confirmHistory(admin)
  await openSection(admin,'Report')
  const personal=admin.locator('.practice-brief')
  await personal.locator('summary').click()
  const registered = personal.getByLabel('Registered name at the practice')
  const code = personal.getByLabel('Private reference from my visit')
  const show = personal.getByRole('button', { name: 'Preview personal summary' })
  const preview = personal.getByRole('region', { name: 'Personal consultation summary' })
  await registered.fill('Wrong fictional name')
  await code.fill(privateCode)
  await show.click()
  await expect(personal.getByRole('alert')).toContainText('handoff is unavailable')
  await expect(preview).toHaveCount(0)
  await registered.fill(patientName)
  await show.click()
  await expect(preview).toBeVisible()
  await personal.getByRole('button', { name: 'Discard preview' }).click()
  await expect(preview).toHaveCount(0)
  await expect(code).toHaveValue('')
  await expect(registered).toHaveValue('')
  await registered.fill(patientName)
  await code.fill(privateCode)
  await show.click()
  await expect(preview.getByRole('alert').first()).toContainText('Active warning')
  await expect(preview).toContainText(ownConcern)
  const text=await preview.innerText()
  const approve=personal.getByRole('button',{name:'Approve one read'})
  await expect(approve).toBeDisabled()
  await personal.getByRole('checkbox').check()
  await approve.click()
  await expect(personal.getByRole('status')).toContainText('Approved for one read')
  await layoutFits(admin)
  await clinic.setViewportSize({width:360,height:800})
  const receiver=clinic.locator('.practice-brief')
  await receiver.locator('summary').click()
  const read=receiver.getByRole('button',{name:'Read approved summary once'})
  await expect(read).toBeDisabled()
  await receiver.getByRole('checkbox').check()
  await read.click()
  const single=receiver.getByRole('region',{name:'Personal consultation summary'})
  await expect(single).toBeVisible()
  expect(await single.innerText()).toBe(text)
  await expect(single.getByRole('alert').first()).toContainText('Active warning')
  await layoutFits(clinic)
  await expect(single.getByRole('alert').first()).toHaveCSS('flex-direction', 'column')
  await accessible(clinic, 'personal consultation summary')
  await single.screenshot({path:info.outputPath('personal-consultation.png')})
  await clinic.emulateMedia({media:'print'})
  await expect(single).toBeHidden()
  await clinic.emulateMedia({media:'screen'})
  await receiver.getByRole('button',{name:'Close summary'}).click()
  await expect(clinic.getByText(ownConcern,{exact:true})).toHaveCount(0)
  expect((await clinic.request.get('/api/encounters/'+ownID)).status()).toBe(404)
  expect(JSON.stringify(await (await clinic.request.get('/api/encounters/'+id)).json())).not.toContain(ownConcern)
  await remove(admin)
  await other.close()

  // The owner's log shows who read the history.
  await page.goto('/')
  await expect(page.getByRole('heading', { name: 'Encounter record' })).toBeVisible()
  await admin.goto('/clinic')
  const adminRow = admin.getByRole('row', {name:new RegExp(patientName)})
  await adminRow.getByText('Emergency read for '+patientName,{exact:true}).click()
  const choices=adminRow.getByLabel('Covering clinician')
  await expect(choices.locator('option').filter({hasText:'Dr '+tag})).toHaveCount(0)
  const option=choices.locator('option').filter({hasText:'Cover '+tag})
  await expect(option).toHaveCount(1)
  await choices.selectOption(await option.getAttribute('value') as string)
  await adminRow.getByLabel('Emergency reason').selectOption('urgent_cover')
  await expect(adminRow.getByRole('button',{name:'Allow one emergency read'})).toBeDisabled()
  await adminRow.getByLabel(/I verified the person, recipient/).check()
  await adminRow.getByRole('button',{name:'Allow one emergency read'}).click()
  await expect(adminRow.getByRole('status')).toContainText('One read approved')
  const covering=await browser.newContext({viewport:page.viewportSize()})
  const coverPage=await covering.newPage()
  await clinicSignIn(coverPage,'cover-'+tag,secret,'Clinic')
  await expect(coverPage.getByText(patientName,{exact:true})).toHaveCount(0)
  await coverPage.getByText('Emergency access',{exact:true}).click()
  await coverPage.getByLabel(/I verified the visit reference/).check()
  await coverPage.getByRole('button',{name:'Open once'}).click()
  const limited=coverPage.locator('.emergency-summary')
  await expect(limited).toContainText(patientName)
  await expect(limited).toContainText(concern)
  await layoutFits(coverPage)
  await coverPage.setViewportSize({width:320,height:640})
  await layoutFits(coverPage)
  await coverPage.emulateMedia({media:'print'})
  await expect(limited).toBeHidden()
  await coverPage.emulateMedia({media:'screen'})
  await coverPage.getByRole('button',{name:'Close emergency summary'}).click()
  await expect(coverPage.getByText('No pending events.',{exact:true})).toBeVisible()
  expect((await coverPage.request.get('/api/encounters/'+id)).status()).toBe(404)
  await covering.close()
  const log = admin.getByRole('region', { name: 'Access log' })
  await log.getByRole('button', { name: 'Show the log' }).click()
  const auditSummary=log.getByText('Check audit integrity and export')
  await auditSummary.click()
  await log.getByRole('button',{name:'Verify audit history'}).click()
  await expect(log.getByRole('status')).toContainText('Verified through event')
  const checkpoint=await log.locator('code').innerText()
  const auditDownload=admin.waitForEvent('download')
  await log.getByRole('button',{name:'Download monitoring file'}).click()
  const redacted=await readFile((await (await auditDownload).path())!,'utf8')
  expect(redacted).toContain('"category":"audit_export"')
  const auditRows=redacted.trim().split('\n').map(v=>JSON.parse(v))
  expect(auditRows.at(-1).checkpoint).toMatch(/^\d+\.[a-f0-9]{64}$/)
  expect(auditRows.slice(0,-1).every(v=>v.index>0 && v.category && v.at && v.role)).toBe(true)
  for(const text of [patientName,id,'91-7171-1611-7181'])expect(redacted).not.toContain(text)
  await auditSummary.click()
  await expect(log.getByRole('row', { name: /clinician:\d+ access GET \/api\/encounters\/\{id\}\/brief/ }).first()).toBeVisible()
  await expect(log.getByRole('row', { name: /patient:\w+ visit_history_started/ }).first()).toBeVisible()

  // The owner deletes the patient's record: the visit and its history go with it.
  const records = admin.getByRole('region', { name: 'Clinic records' })
  await records.getByLabel('Find a record by name, record number or ABHA').fill('91-7171-1611-7181')
  await records.getByRole('button', { name: 'Find records' }).click()
  await records.getByRole('button', { name: 'Delete record for ' + patientName }).click()
  await records.getByLabel('Find a record by name, record number or ABHA').fill('unrelated')
  await expect(records.getByRole('button',{name:/Yes, delete everything/})).toHaveCount(0)
  await records.getByLabel('Find a record by name, record number or ABHA').fill('91-7171-1611-7181')
  await records.getByRole('button', { name: 'Find records' }).click()
  await expect(records.getByRole('button',{name:/Yes, delete everything/})).toHaveCount(0)
  await records.getByRole('button', { name: 'Delete record for ' + patientName }).click()
  await expect(admin.getByRole('row', { name: new RegExp(patientName) })).toBeVisible()
  await layoutFits(admin)
  await records.getByRole('button', { name: 'Yes, delete everything for ' + patientName }).click()
  await expect(records.getByRole('status')).toHaveText('Deleted the record for ' + patientName + ', with 1 history.')
  await expect(admin.getByRole('row', { name: new RegExp(patientName) })).toHaveCount(0)
  expect((await admin.request.get('/api/encounters/' + id)).status()).toBe(404)
  // The patient's device no longer has a session for the deleted visit.
  expect((await page.request.get('/api/visit')).status()).toBe(401)
  await log.getByRole('button', { name: 'Refresh the log' }).click()
  await expect(log.getByRole('row', { name: /owner patient_deleted/ }).first()).toBeVisible()
  await auditSummary.click()
  await log.getByLabel('Earlier checkpoint (optional)').fill(checkpoint)
  await log.getByRole('button',{name:'Verify audit history'}).click()
  await expect(log.getByRole('status')).toContainText('Verified through event')
  await third.close()
})
test('A slow model leaves intake immediately and completes the same saved encounter after reopening', async ({
  page,
}, info) => {
  const concern =
    'Fictional slow-model check ' + info.project.name + ' ' + randomUUID()
  await enter(page)
  await configure(page, 'compatible', 'fixture-slow-interview')
  const id = await start(page, { concern, age: 42 })
  const status = page.getByRole('status').filter({ hasText: 'Preparing your next interview question' })
  const timer = page.getByRole('timer', { name: 'Elapsed wait' })
  await expect(status).toContainText('fixture-slow-interview')
  await expect(timer).toHaveText(/Waiting 0:0[1-9]/)
  await expect(timer).toHaveAttribute('aria-live', 'off')
  await page.emulateMedia({ reducedMotion: 'reduce' })
  await expect(page.locator('.model-wait .spin')).toHaveCSS('animation-name', 'none')
  await layoutFits(page)
  await expect(page.getByRole('button', { name: 'Save answer' })).toHaveCount(0)
  await page.getByRole('button', { name: 'Review saved history now' }).click()
  await expect(
    page.getByRole('button', { name: 'Confirm my history' }),
  ).toBeDisabled()
  await page
    .getByRole('navigation', { name: 'Encounter sections' })
    .getByRole('button', { name: 'Interview', exact: true })
    .click()
  await page
    .getByRole('button', { name: 'Pause and return to journal', exact: true })
    .click()
  const row = page.getByRole('button', { name: new RegExp(concern) })
  await expect(row).toContainText('Waiting for model')
  await row.click()
  await expect(timer).toHaveText(/Waiting 0:0[1-9]/)
  await expect(
    page.getByRole('heading', {
      name: 'When did you first notice the change?',
    }),
  ).toBeVisible({ timeout: 10000 })
  await expect(page.getByRole('status').filter({ hasText: 'Your next question is ready.' })).toBeVisible()
  await expect(timer).toHaveCount(0)
  expect(
    (await (await page.request.get('/api/encounters/' + id)).json()).turns,
  ).toHaveLength(1)
  await page.getByRole('button', { name: 'History review', exact: true }).click()
  await confirmHistory(page)
  await page.route('**/api/encounters/' + id, route => route.abort('failed'), { times: 1 })
  await acknowledgeAndAssess(page)
  await expect(page.getByRole('status').filter({ hasText: 'Preparing topics to raise at your visit' })).toBeVisible()
  await expect(page.getByRole('status').filter({ hasText: 'Reconnecting to your installation' })).toBeVisible()
  await expect(timer).toHaveCount(0)
  await expect(timer).toBeVisible({ timeout: 8000 })
  await expect(page.getByRole('status').filter({ hasText: 'The model needs more information.' })).toBeVisible({ timeout: 12000 })
  await expect(timer).toHaveCount(0)
  await remove(page)
})

test('A mixed-language diary keeps its urgent warning through a late read and clears the deleted entry', async ({ page }, info) => {
  await enter(page)
  let release!: () => void
  let pending!: () => void
  const pause = new Promise<void>(resolve => { release = resolve })
  const captured = new Promise<void>(resolve => { pending = resolve })
  const finished = page.waitForResponse(r => r.url().endsWith('/api/diary') && r.request().method() === 'GET')
  await page.route('**/api/diary', async route => {
    const response = await route.fetch()
    pending()
    await pause
    await route.fulfill({ response })
  }, {times:1})
  const open = page.getByRole('button', { name: 'It happened again', exact:true })
  await open.click()
  const episode = 'Mujhe bukhar nahi hai. I have crushing chest pain right now.'
  const alert = page.locator('.screen-alert')
  const item = page.getByRole('article').filter({hasText:episode})
  try {
    await captured
    await page.getByLabel('What happened?',{exact:true}).fill(episode)
    await page.getByRole('button',{name:'Save episode locally'}).click()
    await expect(alert).toContainText('Seek emergency care now')
    await expect(alert).toContainText('could not check')
    await expect(alert).toContainText('“Mujhe”')
    await layoutFits(page)
    await alert.screenshot({path:info.outputPath('mixed-language.png')})
  } finally { release() }
  await (await finished).finished()
  await page.evaluate(() => new Promise<void>(resolve => requestAnimationFrame(() => requestAnimationFrame(() => resolve()))))
  await expect(item).toContainText('Urgent warning')
  await expect(item).toContainText('could not check')
  await item.getByRole('button',{name:'Delete diary entry'}).click()
  await item.getByRole('button',{name:'Confirm deletion from diary'}).click()
  await expect(item).toHaveCount(0)
  await expect(alert).toHaveCount(0)
  await page.getByRole('button',{name:'Back to journal'}).click()
  await open.click()
  const other = 'मुझे खांसी है'
  await page.getByLabel('What happened?',{exact:true}).fill(other)
  await page.getByRole('button',{name:'Save episode locally'}).click()
  await expect(alert).toContainText('Language assistance needed')
  await expect(alert).toContainText(other)
  await page.getByRole('button',{name:'Back to journal'}).click()
  await open.click()
  const stored = page.getByRole('article').filter({hasText:other})
  await expect(stored).toContainText('Language assistance needed')
  await expect(item).toHaveCount(0)
  await stored.getByRole('button',{name:'Delete diary entry'}).click()
  await stored.getByRole('button',{name:'Confirm deletion from diary'}).click()
  await expect(stored).toHaveCount(0)
})

test('Closing all sessions clears the old journal before a fresh workspace loads', async ({ page }) => {
  await enter(page)
  await configure(page, 'demo')
  await start(page)
  await page.getByRole('button', { name: 'End every session', exact:true }).click()
  await expect(page.getByLabel('Username', {exact:true})).toBeVisible()
  let release!: () => void
  const waiting = new Promise<void>(resolve => { release = resolve })
  await page.route('**/api/settings', async route => {
    await waiting
    await route.fulfill({status:503, json:{error:'Settings temporarily unavailable'}})
  }, {times:1})
  await page.getByLabel('Username', {exact:true}).fill(owner)
  await page.getByLabel('Password', {exact:true}).fill(password!)
  await page.getByRole('button',{name:'Sign in',exact:true}).click()
  try {
    await expect(page.getByText('Loading your workspace…')).toBeVisible()
    await expect(page.getByRole('heading',{name:'Encounter journal'})).toHaveCount(0)
    await expect(page.getByText(sample,{exact:true})).toHaveCount(0)
    await expect(page.locator('.screen-encounter')).toHaveCount(0)
  } finally {
    release()
  }
  await expect(page.getByRole('alert').filter({hasText:'Settings temporarily unavailable'})).toBeVisible()
  await page.getByRole('button',{name:'Dismiss error'}).click()
  await page.getByRole('button',{name:'Reload workspace'}).click()
  await expect(page.getByRole('heading',{name:'Encounter journal'})).toBeVisible()
  await expect(page.getByText(sample,{exact:true}).first()).toBeVisible()
})

test('Emergency guidance precedes saving corrections and survives a failed safety check', async ({ page }, info) => {
  await enter(page)
  await configure(page, 'demo')
  const id = await start(page)
  await page.getByRole('button', { name: 'Review history now' }).click()
  await page.getByRole('button', {name:/Correct answer: Do you think you may be having a medical emergency/}).click()
  const correction = page.getByRole('group', {name:'Are you reporting a possible emergency right now?'})
  await correction.getByLabel('Yes', {exact:true}).check()
  await expect(correction.getByRole('alert')).toContainText('Seek local emergency care immediately.')
  await page.locator('.inline-editor').getByRole('button', {name:'Cancel'}).click()
  const check = page.getByRole('region', { name:'A quick safety check' })
  const now = check.getByRole('button', { name:'I may be having an emergency now' })
  const path = '/api/encounters/' + id + '/actions'
  await page.route('**' + path, route => route.fulfill({status:503,json:{error:'Fictional interruption'}}), {times:1})
  const failed = page.waitForResponse(r => r.url().endsWith(path) && r.status() === 503)
  await now.click()
  await failed
  await expect(now).toBeEnabled()
  await expect(check.getByRole('alert')).toContainText('Seek local emergency care immediately.')
  await layoutFits(page)
  await check.screenshot({path:info.outputPath('immediate-notice.png')})
  const saved = page.waitForResponse(r => r.url().endsWith(path) && r.ok())
  await now.click()
  const next = await (await saved).json()
  expect(next.warnings.filter((w:{rule:string; active:boolean})=>w.rule === 'explicit_screen' && w.active)).toHaveLength(1)
  await expect(page.getByText('Seek local emergency care immediately.', {exact:false}).first()).toBeVisible()
})

test('A lost episode receipt can be recovered without a duplicate or a changed warning', async ({ page }) => {
  await enter(page)
  await page.getByRole('button', { name: 'It happened again', exact: true }).click()
  const words = 'Fictional follow-up ' + randomUUID()
  const field = page.getByRole('textbox', { name:'What happened?', exact:true })
  const urgent = page.getByLabel('This is happening now')
  await field.fill(words)
  await urgent.check()
  const local = page.getByRole('alert').filter({hasText:'Seek local emergency care immediately.'})
  await expect(local).toBeVisible()
  let resume!: () => void
  const waiting = new Promise<void>(resolve => { resume = resolve })
  let committed!: () => void
  const ready = new Promise<void>(resolve => { committed = resolve })
  let saved: unknown
  await page.route('**/api/diary', async route => {
    if (route.request().method() !== 'POST' || saved) return route.continue()
    const response = await route.fetch()
    expect(response.ok()).toBeTruthy()
    saved = await response.json()
    committed()
    await waiting
    await route.abort('failed')
  })
  const save = page.getByRole('button', { name: 'Save episode locally' })
  await save.click()
  await ready
  try {
    await expect(local).toBeVisible()
    await expect(field).toBeDisabled()
    await expect(urgent).toBeDisabled()
    await expect(save).toBeDisabled()
    await expect(page.getByText('Saving your episode…')).toBeVisible()
  } finally {
    resume()
  }
  await expect(save).toBeEnabled()
  await expect(field).toHaveValue(words)
  await expect(urgent).toBeChecked()
  await expect(local).toBeVisible()
  const retry = page.waitForResponse(r => r.url().endsWith('/api/diary') && r.request().method() === 'POST')
  await save.click()
  expect(await (await retry).json()).toEqual(saved)
  await expect(page.locator('.screen-alert')).toContainText('Seek emergency care now')
  await page.getByRole('button', { name: 'Back to journal' }).click()
  await page.getByRole('button', { name: 'It happened again', exact: true }).click()
  await expect(page.getByRole('article').filter({ hasText: words })).toHaveCount(1)
})

test('Diary search stays on device and only visible selections can be approved', async ({ page }, info) => {
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await page.getByRole('button', { name: 'It happened again', exact: true }).click()
  const tag = randomUUID()
  const story = 'Fictional morning walk ' + tag
  const query = page.getByLabel('Search episode text')
  const first = page.getByLabel('Started on or after')
  const last = page.getByLabel('Started on or before')
  const row = page.getByRole('article').filter({ hasText: story })
  await page.getByLabel('What happened?', { exact: true }).fill(story)
  await page.getByLabel('When did it start?').fill('2025-01-02T23:50')
  await page.getByLabel('When did it end, if known?').fill('2025-01-03T00:20')
  await page.getByLabel('This is happening now').check()
  await page.getByRole('button', { name: 'Save episode locally' }).click()
  await expect(row).toContainText('Ended')
  const warning = page.locator('.screen-alert')
  await expect(warning).toContainText('Seek emergency care now')
  const traffic: string[] = []
  page.on('request', req => traffic.push(req.url() + ' ' + (req.postData() ?? '')))
  await query.fill(tag.toUpperCase())
  await first.fill('2025-01-02')
  await last.fill('2025-01-02')
  await expect(page.getByRole('article')).toHaveCount(1)
  await expect(row).toBeVisible()
  await row.getByRole('button', { name: 'Delete diary entry' }).click()
  await first.fill('2025-01-03')
  await expect(page.getByRole('alert').filter({hasText:'The last date'})).toBeVisible()
  await last.fill('2025-01-03')
  await expect(page.getByText('No episodes match these filters.')).toBeVisible()
  await expect(row).toHaveCount(0)
  await expect(warning).toBeVisible()
  await page.getByRole('button', { name: 'Clear diary filters' }).click()
  await expect(row.getByRole('button', { name: 'Delete diary entry' })).toBeVisible()
  await query.fill('morning walk ' + tag.toUpperCase())
  await expect(row).toBeVisible()
  await query.fill('Morning walk')
  await first.fill('2025-01-02')
  await last.fill('2025-01-03')
  await query.blur()
  await layoutFits(page)
  await page.getByRole('group', { name: 'Find an episode' }).screenshot({path:info.outputPath('diary-search.png')})
  expect(traffic.some(t => t.includes(tag.toUpperCase()))).toBe(false)
  expect(page.url()).not.toContain(tag)
  await page.route('**/api/diary', route => route.fulfill({status:503,json:{error:'Unavailable'}}), {times:1})
  await row.getByRole('button', { name: 'Start a visit with this episode' }).click()
  const consent = page.getByLabel('Include my selections')
  await expect(page.getByText(/A selected episode is unavailable/)).toBeVisible()
  await expect(consent).toBeDisabled()
  await expect(page.getByRole('button', {name:'Start interview',exact:true})).toBeDisabled()
  await page.getByRole('button', { name: 'Try loading the diary again' }).click()
  await expect(page.getByRole('checkbox', {name:new RegExp(tag)})).toBeChecked()
  await expect(consent).toBeEnabled()
  await expect(consent).not.toBeChecked()
  await consent.check()
  await expect(page.getByRole('button', {name:'Start interview',exact:true})).toBeEnabled()
})

test('Earlier diary notices retain their own time and priority when a visit is started', async ({ page }, info) => {
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await page.getByRole('button',{name:'It happened again',exact:true}).click()
  const words = 'I sat down after a walk. ' + randomUUID()
  await page.getByLabel('What happened?',{exact:true}).fill(words)
  await page.getByLabel('This is happening now').check()
  const save = page.waitForResponse(r => r.url().endsWith('/api/diary') && r.request().method() === 'POST')
  await page.getByRole('button',{name:'Save episode locally'}).click()
  const stored = await (await save).json()
  expect(stored.warning.rule).toBe('explicit_screen')
  const article = page.getByRole('article').filter({hasText:words})
  await article.getByRole('button',{name:'Start a visit with this episode'}).click()
  await expect(page.getByRole('checkbox',{name:new RegExp(words.slice(-36))})).toBeChecked()
  await expect(page.getByText(/Earlier diary notice/).first()).toContainText(stored.warning.message)
  await page.getByLabel('Chief concern').fill('Fictional visit to discuss my walk.')
  await page.getByLabel('Interview length').selectOption('short')
  await page.getByLabel('Include my selections').check()
  await page.getByLabel('Age in years').fill('48')
  for (const label of ['Is the concern related to pregnancy?', 'Are you reporting a possible emergency right now?'])
    await page.getByRole('group',{name:label}).getByLabel('No',{exact:true}).check()
  await page.getByLabel('I understand the experimental-use notice').check()
  await page.getByRole('button',{name:'Start interview',exact:true}).click()
  const exported = await grabReport(page)
  const earlier = exported.warnings.filter((w:{fromDiary?:boolean})=>w.fromDiary)
  expect(earlier).toHaveLength(1)
  expect(earlier[0]).toMatchObject({active:false,createdAt:stored.recordedAt,rule:'explicit_screen',
    policyVersion:stored.warning.policyVersion,quote:stored.warning.quote,message:stored.warning.message})
  expect(exported.warnings.some((w:{active:boolean})=>w.active)).toBe(false)
  const warning = page.locator('.screen-encounter .report-warnings')
  await expect(warning).toContainText('Earlier diary notice')
  await expect(warning).not.toContainText('since corrected')
  await page.getByRole('button',{name:'Clinician brief',exact:true}).click()
  const brief = page.locator('.screen-encounter article.brief')
  await expect(brief.locator('.diary-history')).toContainText(stored.warning.message)
  await layoutFits(page)
  await brief.locator('.diary-history').screenshot({path:info.outputPath('diary-notice.png')})
  await page.emulateMedia({media:'print'})
  await expect(page.locator('.print-only .diary-history')).toContainText(stored.warning.message)
  await page.pdf({format:'A4',path:info.outputPath('earlier-diary-brief.pdf')})
})

test('A user records an episode, reviews dictated words and selectively includes it in a return visit with a witness', async ({
  page,
  context,
}, info) => {
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  const suffix = randomUUID()
  // Model-free builds exercise the same microphone and transcript review
  // journey using the existing test transcript and a capability fixture.
  if (process.env.CLINICAL_E2E_SPEECH_FIXTURE === '1')
    await page.route('**/api/voice', async route => {
      const caps = await (await route.fetch()).json()
      expect(caps.local).toBe(false)
      expect(caps.openai).toBe(false)
      await route.fulfill({ json: { ...caps, local: true } })
    })
  const episode = 'My left hand shook for 15 minutes. ' + suffix
  await page
    .getByRole('button', { name: 'It happened again', exact: true })
    .click()
  await page
    .getByRole('button', { name: 'Tell me what happened aloud' })
    .click()
  const mode = page.getByLabel('Transcription method')
  await expect(mode.locator('option[value="openai"]')).toHaveJSProperty(
    'disabled',
    true,
  )
  await context.grantPermissions(['microphone'])
  let posted = false
  await page.route('**/api/voice?destination=local', async (route) => {
    const pcm = route.request().postDataBuffer()
    expect(pcm?.subarray(0, 4).toString()).toBe('RIFF')
    expect(pcm!.length).toBeGreaterThan(44)
    expect(route.request().headers()['x-audio-consent']).toBeUndefined()
    posted = true
    await route.fulfill({
      json: { draft: 'My right hand shook for 15 minutes.' },
    })
  })
  await page.getByRole('button', { name: 'Record up to 90 seconds' }).click()
  await expect(
    page.getByRole('button', { name: 'Stop recording' }),
  ).toBeEnabled()
  await page.waitForTimeout(350) // Accumulate PCM from the simulated microphone.
  await page.getByRole('button', { name: 'Stop recording' }).click()
  await page.getByRole('button', { name: 'Transcribe locally' }).click()
  await expect(page.getByLabel('Transcript to review')).toHaveValue(
    /right hand/,
  )
  expect(posted).toBe(true)
  await expect(page.getByLabel('What happened?', { exact: true })).toHaveValue(
    '',
  )
  await expect(
    page.getByRole('button', { name: 'Use reviewed words' }),
  ).toBeDisabled()
  await page.getByLabel('Transcript to review').fill(episode)
  await page.getByLabel('I checked names').check()
  await page.getByRole('button', { name: 'Use reviewed words' }).click()
  await page.getByLabel('These times are approximate').check()
  await page.getByRole('button', { name: 'Save episode locally' }).click()
  await expect(page.getByText(episode, { exact: true })).toBeVisible()
  await page.getByRole('button', { name: 'Back to journal' }).click()
  await page.getByRole('button', { name: 'Start a return visit' }).click()
  await page.getByLabel('Chief concern').fill('Fictional repeated hand shaking')
  await page
    .getByLabel('What question do you want this visit to answer?')
    .fill('When did the pattern change?')
  await page.getByLabel('Interview length').selectOption('short')
  await page.getByRole('checkbox', { name: new RegExp(suffix) }).check()
  await page.getByLabel('Include my selections').check()
  await page.getByLabel('Age in years').fill('48')
  await page
    .getByRole('group', { name: 'Is the concern related to pregnancy?' })
    .getByLabel('No', { exact: true })
    .check()
  await page
    .getByRole('group', {
      name: 'Are you reporting a possible emergency right now?',
    })
    .getByLabel('No', { exact: true })
    .check()
  await page.getByLabel('I understand the experimental-use notice').check()
  const creation = page.waitForResponse(
    (r) =>
      new URL(r.url()).pathname === '/api/encounters' &&
      r.request().method() === 'POST',
  )
  await page
    .getByRole('button', { name: 'Start interview', exact: true })
    .click()
  const created = await (await creation).json()
  expect(
    created.answers.find((a: { kind: string }) => a.kind === 'episode_log')
      .text,
  ).toBe(episode)
  await page
    .getByRole('button', { name: 'Visit preparation', exact: true })
    .click()
  await page
    .getByLabel('What would you like to record?')
    .selectOption('witness')
  const sent = page.waitForEvent('download')
  await page
    .getByRole('button', { name: 'Download blank witness form' })
    .click()
  const invitation = await sent
  await invitation.saveAs(info.outputPath('witness.html'))
  const html = await readFile(info.outputPath('witness.html'), 'utf8')
  expect(html).not.toContain(episode)
  const offline = await context.newPage()
  await offline.setContent(html)
  await offline
    .getByLabel('Your name or relationship')
    .fill('Fictional observer')
  await offline
    .getByLabel('In your own words')
    .fill('I saw their left hand move.')
  const received = offline.waitForEvent('download')
  await offline.getByRole('button', { name: 'Save response file' }).click()
  await (await received).saveAs(info.outputPath('reply.json'))
  await offline.close()
  await page
    .getByLabel('Open returned response')
    .setInputFiles(info.outputPath('reply.json'))
  await expect(page.getByLabel('Witness’s own words')).toHaveValue(
    'I saw their left hand move.',
  )
  await page.getByLabel('Include this attributed account').check()
  await page.getByRole('button', { name: 'Save reviewed entry' }).click()
  await expect(page.getByText('Saved to this encounter.')).toBeVisible()
  const after = await (
    await page.request.get('/api/encounters/' + created.id + '/brief')
  ).json()
  expect(after.agenda).toBe('When did the pattern change?')
  expect(
    after.changes.some(
      (a: { detail: { speaker?: string } }) =>
        a.detail?.speaker === 'Fictional observer',
    ),
  ).toBe(true)
})

test('An unavailable local speech engine leaves cloud submission under per-recording control', async ({
  page,
  context,
}) => {
  await enter(page)
  await context.grantPermissions(['microphone'])
  await page.route('**/api/voice', (route) =>
    route.fulfill({ json: { local: false, openai: true, chatgptPlan: false } }),
  )
  let attempts = 0
  await page.route('**/api/voice?destination=openai', (route) => {
    attempts++
    expect(route.request().headers()['x-audio-consent']).toBe('openai-api')
    expect(route.request().postDataBuffer()?.subarray(0, 4).toString()).toBe(
      'RIFF',
    )
    return attempts === 1
      ? route.fulfill({
          status: 429,
          json: { error: 'Synthetic busy service. Retry the recording.' },
        })
      : route.fulfill({
          json: { draft: 'I took the fictional tablet on Friday.' },
        })
  })
  await page
    .getByRole('button', { name: 'It happened again', exact: true })
    .click()
  await page
    .getByRole('button', { name: 'Tell me what happened aloud' })
    .click()
  await expect(
    page.getByText('Whisper is unavailable on this installation.', {
      exact: false,
    }),
  ).toBeVisible()
  await expect(
    page.getByRole('button', { name: 'Record up to 90 seconds' }),
  ).toBeDisabled()
  await page.getByLabel('Transcription method').selectOption('openai')
  await page.getByRole('button', { name: 'Record up to 90 seconds' }).click()
  await expect(
    page.getByRole('button', { name: 'Stop recording' }),
  ).toBeEnabled()
  await page.waitForTimeout(300)
  await page.getByRole('button', { name: 'Stop recording' }).click()
  const send = page.getByRole('button', {
    name: 'Send this recording to the OpenAI API',
  })
  await expect(send).toBeEnabled()
  expect(attempts).toBe(0)
  await send.click()
  await expect(
    page.getByRole('alert').filter({ hasText: 'Synthetic busy' }),
  ).toBeVisible()
  expect(attempts).toBe(1)
  await send.click()
  await expect(page.getByLabel('Transcript to review')).toHaveValue(
    /tablet on Friday/,
  )
  await expect(
    page.getByRole('button', { name: 'Use reviewed words' }),
  ).toBeDisabled()
  await expect(page.getByLabel('What happened?', { exact: true })).toHaveValue(
    '',
  )
  expect(attempts).toBe(2)
})

test('Open-ended fictional practice preserves an unexpected answer and offers a local photo for any concern', async ({ page }) => {
  await enter(page)
  await configure(page, 'demo')
  await start(page, { concern: 'Things sound different when I hum.', age: 38 })
  const reply = 'It began last week while I was practicing a song.'
  const answer = page.getByLabel('Your answer', { exact: true })
  await expect(page.getByRole('heading', { name: 'When did you first notice what brought you here?' })).toBeVisible()
  await answer.fill(reply)
  await page.getByRole('button', { name: 'Save answer' }).click()
  await expect(page.getByRole('heading', { name: 'What has changed since you first noticed it?' })).toBeVisible()
  await page.getByText('Optional photo of a visible change').click()
  await expect(page.getByLabel('Where do you see the change?')).toBeVisible()
  await page.getByRole('button', { name: 'Review history now' }).click()
  const report = await grabReport(page)
  expect(report.answers).toContainEqual(expect.objectContaining({ text: reply, disposition: 'provided' }))
  expect(report.assessments).toHaveLength(0)
  await remove(page)
})

test('Links, Back and reload keep the user on the same screen', async ({ page }, info) => {
  await enter(page)
  await configure(page, 'demo')
  const id = await start(page)
  await expect(page).toHaveURL(new RegExp('/encounters/' + id + '$'))
  await page.getByRole('button', { name: 'History review', exact: true }).click()
  await expect(page).toHaveURL(new RegExp('/encounters/' + id + '/history$'))
  await page.reload()
  await expect(page.getByRole('heading', { name: 'Encounter record' })).toBeVisible()
  await expect(page).toHaveURL(new RegExp('/encounters/' + id + '/history$'))
  await page.goBack()
  await expect(page).not.toHaveURL(new RegExp('/encounters/' + id))
  await page.goto('/settings')
  await expect(page.getByRole('combobox', { name: 'Provider', exact: true })).toBeVisible()
  await page.route('**/api/encounters/'+id, route => route.abort('connectionreset'),{times:1})
  await page.goto('/encounters/' + id)
  await expect(page.getByRole('button',{name:'Return to journal'})).toBeVisible()
  await expect(page.getByRole('button',{name:'New encounter',exact:true})).toHaveCount(0)
  await page.screenshot({path:info.outputPath('saved-retry.png')})
  await page.getByRole('button',{name:'Retry saved visit'}).click()
  await expect(page.getByRole('heading', { name: 'Encounter record' })).toBeVisible()
  await expect(page).toHaveURL(new RegExp('/encounters/'+id+'/history$'))
  await remove(page)
})

// Automated accessibility checks on the main screens. Serious and critical
// problems fail the run.
async function accessible(page: Page, screen: string) {
  const result = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa']).analyze()
  const serious = result.violations
    .filter((v) => v.impact === 'serious' || v.impact === 'critical')
    .map((v) => screen + ': ' + v.id + ' ' + v.nodes.map((n) => n.target.join(' ')).join(', '))
  expect(serious).toEqual([])
}
test('Main screens pass automated accessibility checks', async ({ page }) => {
  await enter(page)
  await accessible(page, 'journal')
  await configure(page, 'demo')
  await page.getByRole('button', { name: 'New encounter', exact: true }).click()
  await accessible(page, 'intake')
  await page.goto('/')
  const id = await start(page)
  await accessible(page, 'interview')
  await page.getByRole('button', { name: 'History review', exact: true }).click()
  await expect(page).toHaveURL(new RegExp('/encounters/' + id + '/history$'))
  await accessible(page, 'history review')
  await remove(page)
})

test('Daily model limit pauses the connection probe and requires a fresh approval to remove it', async ({ page }, info) => {
  await enter(page)
  await page.getByText('Readiness and operations', { exact: true }).click()
  await page.getByRole('button', { name: 'Check installation' }).click()
  await expect(page.getByText(/^Running build /)).toHaveText(/^Running build \d+\.\d+\.\d+\+(unversioned|git\.[a-f0-9]{40})$/)
  const demand = page.getByRole('region', { name: 'Current demand' })
  await expect(demand).toContainText(/\d+ of [1-8] background workers/)
  await expect(demand).toContainText('Other journals and direct requests are excluded')
  await demand.screenshot({path:info.outputPath('queue-demand.png')})
  const readiness = page.getByRole('region',{ name:'Installation checks' })
  const ownerFilter = readiness.getByLabel('Responsible role')
  const find = readiness.getByRole('searchbox',{ name:'Find a check' })
  await find.fill('Specialist care')
  for (const area of ['Child interviews', 'Pregnancy-related interviews']) {
    await expect(readiness.getByRole('heading',{name:area+' · blocked'})).toBeVisible()
  }
  await layoutFits(page)
  await readiness.screenshot({path:info.outputPath('specialist-scope.png')})
  await readiness.getByRole('button',{name:'Clear filters'}).click()
  await ownerFilter.selectOption({label:'Operator'})
  await find.fill('backup')
  await expect(readiness.getByRole('heading',{name:/Backups ·/})).toBeVisible()
  await expect(readiness.getByRole('heading',{name:/Deployment ·/})).toHaveCount(0)
  await expect(readiness).toContainText('Real-world deployment remains blocked.')
  await layoutFits(page)
  await readiness.evaluate(element=>element.scrollIntoView({block:'center',behavior:'instant'}))
  await readiness.screenshot({path:info.outputPath('check-owner.png')})
  // The download is a fresh check of all areas, independent of UI filters.
  const received = page.waitForEvent('download')
  await page.getByRole('button',{ name:'Download fresh checks' }).click()
  const exported = JSON.parse(await readFile(await (await received).path(), 'utf8'))
  expect(exported.checks.some((c:{area:string;state:string})=>c.area==='Deployment' && c.state==='blocked')).toBe(true)
  expect(exported.pricing.state).toMatch(/^(empty|unavailable|partial|estimated)$/)
  expect(exported.workers.capacity).toBeGreaterThan(0)
  expect(exported.workers.busy).toBeLessThanOrEqual(exported.workers.capacity)
  for (const value of [exported.expiredJobs, exported.unknownOutcomes, exported.unleasedJobs, exported.futureJobs])
    expect(value).toBeGreaterThanOrEqual(0)
  if (!exported.pricing.priced) expect(exported.pricing.subtotalUSD).toBeNull()
  await find.fill('no such check')
  await expect(readiness).toContainText('No checks match.')
  await readiness.getByRole('button',{name:'Clear filters'}).click()
  await expect(readiness.getByRole('heading',{ name:'Integrations · optional' })).toBeVisible()
  const limits = page.getByRole('region', { name: 'Daily model request limits' })
  const change = limits.getByText('Change connection test limit', { exact: true })
  await change.click()
  const input = limits.getByLabel('Daily request limit for connection test', { exact: true })
  const confirm = limits.getByRole('checkbox', { name: /I authorize this installation/ })
  const save = limits.getByRole('button', { name: 'Save connection test limit' })
  await input.fill('1.5')
  await expect(save).toBeDisabled()
  await input.fill('1')
  await confirm.check()
  await input.fill('0')
  await expect(save).toBeDisabled()
  await expect(confirm).not.toBeChecked()
  await confirm.check()
  await save.click()
  await expect(limits).toContainText('Daily limit 0 · Paused')
  await layoutFits(page)
  const session = await (await page.request.get('/api/session')).json()
  const probe = () => page.request.post('/api/settings/test', {
    headers: { 'X-CSRF-Token': session.csrf },
    data: { provider: { kind:'compatible', endpoint:fixture, model:'fixture-ok', structured:'auto' } },
  })
  const refusal = await probe()
  expect(refusal.status()).toBe(422)
  expect((await refusal.json()).error).toContain('daily request limit')
  await change.click()
  await limits.getByRole('checkbox', { name: 'Remove this daily limit' }).check()
  await expect(save).toBeDisabled()
  await confirm.check()
  await accessible(page, 'task request limits')
  await save.focus()
  const edit = limits.getByRole('group', { name: 'Connection test · installation owner' })
  await edit.evaluate(element => element.scrollIntoView({ block: 'center' }))
  await edit.screenshot({ path: info.outputPath('request-limits.png') })
  await save.click()
  await expect(limits).not.toContainText('Daily limit 0 · Paused')
  expect((await probe()).ok()).toBeTruthy()
  await page.getByRole('button', { name: 'Recheck now' }).click()
  await expect(limits.getByText('No daily limit', { exact: false })).toHaveCount(4)
  await limits.getByText('Recorded model work by task', {exact:true}).click()
  await expect(limits.getByRole('heading',{name:'Fictional interview check'})).toBeVisible()
  await expect(limits.getByRole('heading',{name:'Connection test',exact:true})).toHaveCount(2)
  await layoutFits(page)
})

test('Fictional clinic on a throttled phone, scoped research, referral and safe reset', async ({page,browser},info) => {
  test.setTimeout(160000)
  await enter(page)
  const personal = await (await page.request.get('/api/encounters')).json()
  const manifest=await page.request.get('/app.webmanifest')
  expect(manifest.headers()['cache-control']).toBe('no-store')
  const shortcut=await manifest.json()
  expect(shortcut.start_url).toBe('/')
  for(const icon of shortcut.icons){
    expect(icon.src).toMatch(/^\/healthctl-\d+\.png$/)
    const response=await page.request.get(icon.src)
    expect(response.status()).toBe(200)
    expect(response.headers()['content-type']).toBe('image/png')
  }
  await page.getByText('Setup and troubleshooting',{exact:true}).click()
  await page.getByRole('searchbox',{name:'Search local help'}).fill('backup')
  await expect(page.getByText('Restore or reset access',{exact:true})).toBeVisible()
  await page.getByText('Setup and troubleshooting',{exact:true}).click()
  await page.getByText('Readiness and operations',{exact:true}).click()
  await page.getByRole('button',{name:'Check installation'}).click()
  await expect(page.getByRole('heading',{name:'Deployment · blocked'})).toBeVisible()
  await page.screenshot({path:info.outputPath('operations.png'),fullPage:true})
  await page.getByText('Readiness and operations',{exact:true}).click()
  await page.getByRole('button',{name:'Evaluate healthctl'}).click()
  await page.screenshot({path:info.outputPath('starting-views.png')})
  await page.getByRole('button',{name:'Enter fictional clinic'}).click()
  await expect(page.getByText('Fictional clinic · Simulation only')).toBeVisible()
  expect((await page.request.get('/api/settings')).status()).toBe(403)
  const tag = randomUUID().slice(0,8)
  await page.getByText('Timed exercise and process comparison').click()
  await page.getByLabel('Fictional department').selectOption('respiratory')
  await page.getByLabel('Usual process per visit').fill('12')
  await page.getByLabel('integration',{exact:true}).check()
  await page.getByRole('button',{name:'Start timed exercise'}).click()
  await expect(page.getByText(/In progress ·/)).toBeVisible()
  await page.screenshot({path:info.outputPath('rehearsal.png'),fullPage:true})
  await page.getByText('Timed exercise and process comparison').click()
  const user = 'demo-doctor-'+tag
  const pass = randomUUID()
  const accounts = page.getByRole('region', { name:'Staff and clinician accounts' })
  await accounts.getByLabel('Name shown').fill('Demo specialist')
  await accounts.getByLabel('Username').fill(user)
  await accounts.getByLabel('Password (at least 12 characters)').fill(pass)
  await accounts.getByLabel('Kind of account').selectOption({label:'Clinician'})
  await accounts.getByRole('button',{name:'Add account'}).click()
  await expect(accounts.getByText('Demo specialist · '+user+' · Clinician')).toBeVisible()
  const desk = page.getByRole('region',{name:'Front desk'})
  await desk.getByLabel('Person’s name').fill('Fictional Ivy')
  await desk.getByLabel('Hospital record number (optional)').fill('SYN-001')
  await desk.getByLabel('Year of birth (optional)').fill('1984')
  await desk.getByRole('button',{name:'Register and start visit'}).click()
  await expect(desk.locator('.visit-qr')).toBeVisible()
  const original = await desk.locator('.visit-link').innerText()
  await desk.getByRole('button',{name:'Hide link'}).click()
  await expect(desk.locator('.visit-link,.visit-qr')).toHaveCount(0)
  await page.route('**/api/clinic/visits/*/link/status',route=>route.abort(),{times:1})
  await desk.getByRole('button',{name:'Check and show link'}).click()
  await expect(desk.getByText(/Could not verify this link/)).toBeVisible()
  await expect(desk.locator('.visit-link,.visit-qr')).toHaveCount(0)
  await desk.getByRole('button',{name:'Check and show link'}).click()
  await expect(desk.locator('.visit-qr')).toBeVisible()
  expect((await desk.locator('.visit-link').innerText())===original).toBe(true)
  // Keep the administrator, receptionist, visitor and clinician in distinct sessions.
  const receptionUser = 'demo-reception-'+tag
  const receptionPass = randomUUID()
  await accounts.getByLabel('Name shown').fill('Demo reception')
  await accounts.getByLabel('Username').fill(receptionUser)
  await accounts.getByLabel('Password (at least 12 characters)').fill(receptionPass)
  await accounts.getByLabel('Kind of account').selectOption({label:'Front desk'})
  await accounts.getByRole('button',{name:'Add account'}).click()
  await expect(accounts.getByText('Demo reception · '+receptionUser+' · Front desk')).toBeVisible()
  const staffCtx = await browser.newContext(info.project.name === 'mobile' ? {viewport:{width:360,height:800},isMobile:true,hasTouch:true} : {})
  const reception = await staffCtx.newPage()
  await clinicSignIn(reception,receptionUser,receptionPass,'Front desk')
  const staffDay = reception.getByRole('region',{name:'Visits for the day'})
  await staffDay.getByRole('button',{name:'New link for Fictional Ivy'}).click()
  await expect(staffDay.getByRole('img',{name:'QR code for this private visit link'})).toBeVisible()
  const url = await staffDay.locator('.visit-link').innerText()
  const stale = desk.getByText(/This link is no longer current/)
  await expect(stale).toBeVisible({timeout:12000})
  await expect(desk.locator('.visit-link,.visit-qr')).toHaveCount(0)
  await expect(desk.getByRole('link',{name:'Start on this device'})).toHaveCount(0)
  await layoutFits(page)
  await stale.locator('xpath=ancestor::aside').screenshot({path:info.outputPath('superseded-link.png')})
  // Never include a live invitation in the failure message.
  expect(url !== original && /\/visit#[0-9a-f]{64}$/.test(url)).toBe(true)
  const phone = await browser.newContext({viewport:{width:360,height:800},isMobile:true,hasTouch:true})
  const intake = await phone.newPage()
  const cdp = await phone.newCDPSession(intake)
  await cdp.send('Network.enable')
  await cdp.send('Network.emulateNetworkConditions',{offline:false, latency:100,downloadThroughput:250000,uploadThroughput:64000})
  await intake.goto(url)
  await expect(intake.getByRole('heading',{name:'Before your visit'})).toBeVisible({timeout:20000})
  expect(intake.url()).not.toContain('#')
  await intake.getByLabel('What is the main reason for today’s visit?').fill(sample)
  await intake.getByLabel('Person’s age in years').fill('42')
  for(const name of ['Is the concern related to pregnancy?','Are you reporting a possible emergency right now?'])
    await intake.getByRole('group',{name}).getByLabel('No',{exact:true}).check()
  await intake.getByLabel('I have read both notices above and agree to continue.').check()
  await layoutFits(intake)
  await intake.screenshot({path:info.outputPath('fictional-intake.png')})
  await intake.getByRole('button',{name:'Start my history'}).click()
  await intake.getByRole('button',{name:'Review history now'}).click()
  await confirmHistory(intake)
  await expect(intake.getByRole('heading',{name:'Thank you. Your history is saved.'})).toBeVisible()
  const clinCtx = await browser.newContext(info.project.name === 'mobile' ? {viewport:{width:360,height:800},isMobile:true,hasTouch:true} : {})
  const clinician = await clinCtx.newPage()
  await clinicSignIn(clinician,user,pass,'Clinic')
  const worksheetTitle = 'Calculator examples · fictional inputs'
  await expect(page.getByText(worksheetTitle)).toHaveCount(0)
  await expect(intake.getByText(worksheetTitle)).toHaveCount(0)
  await clinician.getByText(worksheetTitle).click()
  await clinician.getByRole('button', {name:'Load fixed examples'}).click()
  const scorePanel = clinician.getByRole('region', {name:'Fixed example'})
  await expect(scorePanel.getByRole('heading', {name:'BMI · 24.2 kg/m²'})).toBeVisible()
  const calculation = clinician.getByLabel('Choose a calculation')
  await expect(calculation.locator('option')).toHaveCount(7)
  await calculation.selectOption({label:'eGFR · CKD-EPI 2021'})
  await expect(scorePanel).toContainText('126 mL/min/1.73 m²')
  await expect(scorePanel).toContainText('missing creatinine')
  await expect(scorePanel).not.toContainText('Fictional Ivy')
  await calculation.selectOption({label:'PHQ-9'})
  await expect(scorePanel).toContainText('separate safety check interrupted')
  await expect(scorePanel).toContainText('earlier result is outdated')
  await layoutFits(clinician)
  await scorePanel.screenshot({path:info.outputPath('fixed-score.png')})
  await clinician.getByText(worksheetTitle).click()
  await clinician.getByRole('button',{name:'Measurements for Fictional Ivy'}).click()
  await clinician.getByLabel('Measured value',{exact:false}).fill('118/82')
  await clinician.getByRole('button',{name:'Save reading'}).click()
  await expect(clinician.getByText('Reading #1 saved.')).toBeVisible()
  await expect(clinician.getByText(/#1 · blood pressure · 118/)).toBeVisible()
  await clinician.locator('.measurement').screenshot({path:info.outputPath('measurements.png')})
  const vitalFile=clinician.waitForEvent('download')
  await clinician.getByRole('button',{name:'Download current measurements'}).click()
  const vitalData=await readFile((await (await vitalFile).path())!,'utf8')
  expect(vitalData).toContain('Fictional rehearsal')
  expect(vitalData).not.toContain('Fictional Ivy')
  const bp=JSON.parse(vitalData).entry[1].resource
  expect(bp.component.map((x:{valueQuantity:{value:number}})=>x.valueQuantity.value)).toEqual([118,82])
  await clinician.getByRole('button',{name:'Close measurements'}).click()
  await clinician.getByRole('button',{name:'Open history for Fictional Ivy'}).click()
  {
    const review = clinician.getByRole('region',{name:'Check an answer together'})
    const question = intake.getByRole('region',{name:'Questions from your clinician'})
    await expect(desk.getByText('Check an answer together')).toHaveCount(0)
    await expect(desk.locator('.answer-links')).toHaveCount(0)
    const comparison = clinician.locator('.answer-links')
    await comparison.locator('summary').click()
    await expect(comparison).toContainText(sample)
    await expect(comparison.locator('.research-statement').first()).toBeVisible()
    await expect(comparison.getByRole('link')).toHaveCount(0)
    await layoutFits(clinician)
    await accessible(clinician, 'read only interview comparison')
    await comparison.locator('.research-pair').first().screenshot({path:info.outputPath('compare-clinician.png')})
    await comparison.locator('summary').click()
    await expect(question).toContainText('No request yet.')
    await expect(review.getByLabel('Answer to check')).toBeVisible()
    await review.getByLabel('Answer to check').selectOption({index:1})
    await expect(review).toContainText(sample)
    const ask = review.getByRole('button',{name:'Ask in this visit'})
    await expect(ask).toBeDisabled()
    await review.getByLabel('I checked this answer and approve the request.').check()
    await layoutFits(clinician)
    await accessible(clinician, 'clinician answer approval')
    await review.screenshot({path:info.outputPath('request-review.png')})
    await ask.click()
    await expect(review).toContainText('Waiting for a reply')
    await question.getByRole('button',{name:'Refresh request'}).click()
    await expect(question).toContainText('Does this answer still read correctly?')
    await expect(question).toContainText(sample)
    await layoutFits(intake)
    await accessible(intake, 'answer review on visit phone')
    await question.screenshot({path:info.outputPath('answer-review.png')})
    await question.getByRole('link',{name:'go to this answer'}).click()
    const source = intake.locator('.history-row').filter({hasText:sample})
    await expect(source).toBeFocused()
    await source.getByRole('button',{name:/Correct answer/}).click()
    await source.getByRole('button',{name:'Cancel',exact:true}).click()
    await question.getByRole('button',{name:'Discuss in person'}).click()
    await expect(question).toContainText('You asked to discuss this in person.')
    await review.getByRole('button',{name:'Refresh request'}).click()
    await expect(review).toContainText('would like to discuss this in person.')
  }
  const preview = clinician.getByRole('region', {name:'ABDM downloads'})
  await expect(preview).toContainText('Fictional exercise.')
  await expect(preview).toContainText('Confirmed by the user')
  await expect(preview).toContainText('unverified ABHA')
  await expect(preview).toContainText('report rows')
  await expect(preview).toContainText('no individual profile check or gateway approval')
  const attachment=clinician.getByText('ABDM history with PDF')
  await attachment.click()
  await expect(preview).toContainText('full JSON download')
  await preview.evaluate(el => el.scrollIntoView({block:'start'}))
  await expect(preview).toBeInViewport({ratio:1})
  await expect(clinician.getByRole('button',{name:'Download history with PDF'})).toBeInViewport({ratio:1})
  await preview.screenshot({path:info.outputPath('abdm-preview.png')})
  const savingHistory=clinician.waitForEvent('download')
  await clinician.getByRole('button',{name:'Download history with PDF'}).click()
  const record=JSON.parse(await readFile((await (await savingHistory).path())!,'utf8'))
  expect(record.entry[0].resource.meta.profile[0]).toContain('HealthDocumentRecord')
  expect(record.entry[0].resource.title).toContain('FICTIONAL EXERCISE')
  const attachedPDF=Buffer.from(record.entry[3].resource.content[0].attachment.data,'base64')
  expect(attachedPDF.toString('ascii',0,5)).toBe('%PDF-')
  await writeFile(info.outputPath('attachment-synthetic.pdf'),attachedPDF)
  await attachment.click()
  const lab=clinician.getByText('Test laboratory connector')
  await lab.click()
  await clinician.getByRole('button',{name:'Load fictional ORU'}).click()
  await clinician.getByRole('button',{name:'Check identity and preview'}).click()
  await expect(clinician.getByText('Example marker (EX01) · 12.5 mg/dL')).toBeVisible()
  const accept=clinician.getByRole('button',{name:'Accept test result'})
  await expect(accept).toBeDisabled()
  await clinician.getByLabel('I checked the person, source, order, flags and result.').check()
  await accept.click()
  await expect(clinician.getByText(/MSA\|AA\|MSG-01/)).toBeVisible()
  await expect(clinician.getByText('#1 · Current',{exact:true})).toBeVisible()
  await clinician.getByText('Local message review').locator('..').screenshot({path:info.outputPath('test-result.png')})
  await lab.click()
  await clinician.getByRole('button',{name:'Compare assigned results'}).click()
  const values = clinician.locator('details').filter({hasText:'Accepted lab values · fictional only'})
  await expect(values).toContainText('Example marker · 12.5 mg/dL · Printed flag H')
  await expect(values).toContainText('Printed range 10-12')
  await expect(values).not.toContainText('SYN-001')
  await layoutFits(clinician)
  await values.screenshot({path:info.outputPath('lab-comparison.png')})
  await clinician.getByText('Medicine checks for the clinician').click()
  await expect(clinician.getByText('Computed by the app from fictional-1')).toBeVisible()
  await expect(clinician.getByText('No matched medicines to check.')).toBeVisible()
  // A returned passage must never be presented as the answer to a later query.
  let releaseResearch!: () => void
  const scope = clinician.getByRole('note', { name: 'History attached to this search' })
  await expect(scope).toContainText(/Searching with history revision [1-9]/)
  await expect(scope).toContainText('Standalone evidence search')
  await expect(clinician.getByLabel('Question about this history')).toHaveAccessibleDescription(/local library filters by age/)
  const scopeWidths = await scope.locator('strong, p').evaluateAll(items =>
    items.map(item => item.getBoundingClientRect().width / item.parentElement!.getBoundingClientRect().width))
  expect(scopeWidths).toHaveLength(3)
  expect(Math.min(...scopeWidths)).toBeGreaterThan(0.75)
  await scope.screenshot({path:info.outputPath('research-scope.png')})
  const pendingResearch = new Promise<void>(resolve => {releaseResearch=resolve})
  let readResearch!: () => void
  const read = new Promise<void>(resolve => {readResearch=resolve})
  await clinician.route('**/research',async route=>{
    const reply=await route.fetch()
    readResearch()
    await pendingResearch
    await route.fulfill({response:reply})
  }, {times:1})
  await clinician.getByLabel('Question about this history').fill('hay fever')
  await clinician.getByRole('button',{name:'Find relevant passages'}).click()
  await read
  try {
    await clinician.getByLabel('Question about this history').fill('A different fictional subject')
  } finally {
    releaseResearch()
  }
  await expect(clinician.getByRole('button',{name:'Find relevant passages'})).toBeEnabled()
  await expect(clinician.locator('.research-answer')).toHaveCount(0)
  await clinician.route('**/research',async route=>{
    const response=await route.fetch()
    const answer=await response.json()
    if(route.request().method()==='GET'){
      expect(Object.keys(answer).sort()).toEqual(['checked','corpusVersion','revision'])
      await route.fulfill({response,json:{...answer,corpusVersion:'withdrawn'}})
    }else{
      await route.fulfill({response})
    }
  },{times:2})
  await clinician.getByLabel('Question about this history').fill('hay fever')
  await clinician.getByRole('button',{name:'Find relevant passages'}).click()
  await expect(clinician.getByText(/active sources could not be verified/)).toBeVisible()
  await expect(clinician.locator('.research-answer')).toHaveCount(0)
  await clinician.getByLabel('Question about this history').fill('hay fever')
  await clinician.getByRole('button',{name:'Find relevant passages'}).click()
  await expect(clinician.locator('.research-answer')).toContainText('MedlinePlus')
  const paired = clinician.getByRole('region',{name:'Compare with this history'})
  await expect(paired.locator('.research-pair')).toHaveCount(2)
  await expect(paired).toContainText('Runny nose')
  await clinician.getByLabel('Question about this history').fill('Can hay fever cause sneezing?')
  await clinician.getByRole('button',{name:'Find relevant passages'}).click()
  await expect(paired.locator('.research-pair')).toHaveCount(1)
  await expect(paired).toContainText('Reported present')
  await expect(paired).toContainText('Sneezing')
  await expect(paired).not.toContainText('Runny nose')
  await paired.getByText(/Read answer/).click()
  await expect(paired.getByText(sample,{exact:true})).toBeVisible()
  await layoutFits(clinician)
  await paired.screenshot({path:info.outputPath('research-comparison.png')})
  await clinician.getByLabel('Question about this history').fill('Does hay fever include nasal congestion?')
  await clinician.getByRole('button',{name:'Find relevant passages'}).click()
  await expect(paired).toContainText('No matching current statement')
  await expect(paired).not.toContainText('Reported present')
  await clinician.getByLabel('Recipient and reason').fill('Fictional practice · please review the attached account.')
  await clinician.getByRole('button',{name:'Create draft'}).click()
  await clinician.getByRole('button',{name:'Edit wording'}).click()
  await clinician.getByLabel('Recipient and reason').fill('Fictional practice · please review the revised account.')
  await clinician.getByRole('button',{name:'Save revision'}).click()
  const latest = clinician.locator('.authored').first()
  await latest.getByText('Compare clinician wording and sources',{exact:true}).click()
  const comparison = latest.locator('.document-comparison')
  await expect(comparison).toContainText('Earlier wording · Fictional practice · please review the attached account.')
  await expect(comparison).toContainText('Current wording · Fictional practice · please review the revised account.')
  await expect(comparison).toContainText('Changed · clinician · author')
  await layoutFits(clinician)
  await comparison.screenshot({path:info.outputPath('compare-document.png')})
  const approveDocument = clinician.getByRole('button',{name:'Approve this document only'})
  let approvedId = ''
  await clinician.route('**/drafts',async route=>{
    const reply=await route.fetch()
    expect(reply.ok()).toBeTruthy()
    const doc=await reply.json()
    expect(doc.approved).toBe(true)
    approvedId=doc.id
    await route.abort('failed')
  }, {times:1})
  await approveDocument.click()
  await expect(clinician.locator('.consultation > [role="alert"]')).toBeVisible()
  await approveDocument.click()
  await expect(clinician.locator('.authored').first()).toContainText('Approved document')
  await expect(latest).toHaveAttribute('id','document-'+approvedId)
  await expect(latest).toContainText('please review the revised account.')
  await expect(clinician.locator('.authored')).toHaveCount(3)
  await expect(clinician.getByRole('button',{name:'Print document'})).toHaveCount(1)
  await expect(clinician.getByRole('button',{name:'Copy with sources'})).toHaveCount(1)
  await expect(clinician.locator('.authored').first()).toContainText('Observed blood pressure · 118/82 mmHg')
  await clinician.locator('.authored').first().screenshot({path:info.outputPath('fictional-referral.png')})
  // Exercise the real clipboard inside the disposable browser only.
  await clinCtx.grantPermissions(['clipboard-read','clipboard-write'],{origin:new URL(clinician.url()).origin})
  await latest.getByRole('button',{name:'Copy with sources'}).click()
  await expect(clinician.getByText('Copied the document with source references.')).toBeVisible()
  const copied=await clinician.evaluate(()=>navigator.clipboard.readText())
  expect(copied).toContain('[clinician author]')
  expect(copied).toContain('[app simulation]')
  // Activate print media before the authorization reply reaches the page.
  // Capture visible text synchronously, while print-only selectors apply.
  await clinician.evaluate(()=>{
    window.print=()=>{
      document.body.dataset.referralPrint=document.body.innerText
    }
  })
  await clinician.route('**/document-output',async route=>{
    expect(route.request().postDataJSON()).toEqual({id:approvedId,action:'print'})
    const response=await route.fetch()
    expect(response.ok()).toBe(true)
    await clinician.emulateMedia({media:'print'})
    await route.fulfill({response})
  },{times:1})
  await latest.getByRole('button',{name:'Print document'}).click()
  await expect(clinician.locator('body')).toHaveAttribute('data-referral-print',/Approved document/)
  const printed=await clinician.locator('body').getAttribute('data-referral-print')
  expect(printed).toContain('[clinician · author]')
  expect(printed).toContain('[app · simulation]')
  for(const output of [printed,copied]){
    expect(output).toContain('Fictional exercise only')
    expect(output).toContain('please review the revised account.')
    expect(output).toContain('Observed blood pressure · 118/82 mmHg')
    expect(output).not.toContain('please review the attached account.')
    expect(output).not.toContain('History for Fictional Ivy')
    expect(output).not.toContain('Compare clinician wording')
    expect(output).not.toContain('Clinical workspace')
    expect(output).not.toContain('Copy with sources')
    expect(output).not.toContain('MedlinePlus')
  }
  await clinician.emulateMedia({media:'screen'})
  await expect(clinician.locator('.printing')).toHaveCount(0)
  await expect(clinician.locator('.authored')).toHaveCount(3)
  const reviewTasks = clinician.getByText('Local rechecks for this visit',{exact:true})
  await reviewTasks.click()
  const recheck = clinician.locator('.recheck-list')
  await recheck.getByLabel('What to recheck').fill('Review fictional violet measurement')
  await recheck.getByLabel('Clinician-selected date').fill('2025-07-02')
  const saveRecheck = recheck.getByRole('button',{name:'Save local recheck'})
  await expect(saveRecheck).toBeDisabled()
  await recheck.getByLabel(/I reviewed this visit/).check()
  await saveRecheck.click()
  await expect(recheck.getByRole('heading',{name:'Fictional · Due for recheck'})).toBeVisible()
  await expect(clinician.locator('.clinician-brief')).not.toContainText('violet')
  await expect(clinician.locator('.authored').first()).not.toContainText('violet')
  await layoutFits(clinician)
  await recheck.screenshot({path:info.outputPath('local-recheck.png')})
  const id = (await (await clinician.request.get('/api/clinic/day')).json()).visits[0].encounterId
  expect((await intake.request.get('/api/encounters/'+id+'/drafts')).status()).toBe(403)
  const path = '/api/encounters/'+id
  const assigned = await clinician.request.get(path+'/drafts')
  expect(assigned.status()).toBe(200)
  expect((await assigned.json()).documents.some((item:{id:string,approved:boolean})=>item.id===approvedId && item.approved)).toBe(true)
  const staffSession = await (await reception.request.get('/api/session')).json()
  expect(staffSession.role).toBe('staff')
  expect((await reception.request.get('/api/clinic/day')).status()).toBe(200)
  await staffDay.getByRole('button',{name:'Refresh'}).click()
  await expect(staffDay.getByRole('row',{name:/Fictional Ivy/})).toBeVisible()
  await expect(staffDay.getByRole('button',{name:/Open history/})).toHaveCount(0)
  await expect(staffDay).not.toContainText('please review the revised account.')
  const withheld = await reception.request.get(path+'/drafts')
  expect(withheld.status()).toBe(403)
  expect(withheld.headers()['cache-control']).toBe('no-store')
  expect((await withheld.text()).includes(approvedId)).toBe(false)
  for (const action of ['copy','print']) {
    const denied = await reception.request.post(path+'/document-output',{
      headers:{'X-CSRF-Token':staffSession.csrf},data:{id:approvedId,action},
    })
    expect(denied.status()).toBe(403)
    expect((await denied.text()).includes(approvedId)).toBe(false)
  }
  await page.getByRole('button',{name:'Revoke link for Fictional Ivy'}).click()
  await expect(page.getByRole('button',{name:'Revoke link for Fictional Ivy'})).toHaveCount(0)
  await expect(staffDay.locator('.visit-link,.visit-qr')).toHaveCount(0,{timeout:12000})
  expect((await intake.request.get('/api/visit')).status()).toBe(401)
  await clinician.getByRole('button',{name:'Back to the day’s histories'}).click()
  await clinician.getByText('My assigned rechecks',{exact:true}).click()
  await expect(recheck).toContainText('Fictional Ivy')
  await recheck.getByRole('button',{name:'Open assigned visit'}).click()
  await reviewTasks.click()
  await recheck.getByRole('button',{name:'Review task'}).click()
  await recheck.getByLabel('Outcome date').fill('2025-07-05')
  await recheck.getByLabel(/I reviewed this visit/).check()
  await recheck.getByRole('button',{name:'Mark completed'}).click()
  await expect(recheck).toContainText('Completed on 2025-07-05')
  await clinician.getByRole('button',{name:'Back to the day’s histories'}).click()
  await clinician.getByText('My assigned rechecks',{exact:true}).click()
  await expect(recheck).toContainText('0 open tasks')
  const coverLogin='demo-cover-'+tag
  const coverPass=randomUUID()
  await accounts.getByLabel('Name shown').fill('Demo colleague')
  await accounts.getByLabel('Username').fill(coverLogin)
  await accounts.getByLabel('Password (at least 12 characters)').fill(coverPass)
  await accounts.getByLabel('Kind of account').selectOption({label:'Clinician'})
  await accounts.getByRole('button',{name:'Add account'}).click()
  await expect(accounts.getByText('Demo colleague · '+coverLogin+' · Clinician')).toBeVisible()
  await clinician.getByRole('button',{name:'Open history for Fictional Ivy'}).click()
  await reviewTasks.click()
  await recheck.getByLabel('What to recheck').fill('Review fictional amber measurement')
  await recheck.getByLabel('Clinician-selected date').fill('2025-08-05')
  await recheck.getByLabel('Handoff after reassignment').selectOption({index:1})
  await recheck.getByLabel(/I reviewed this visit/).check()
  await expect(saveRecheck).toBeDisabled()
  await recheck.getByLabel(/I authorize this handoff to Demo colleague/).check()
  await expect(saveRecheck).toBeDisabled()
  await recheck.getByLabel(/I reviewed this visit/).check()
  await saveRecheck.click()
  await expect(recheck).toContainText('After reassignment only')
  const editOffer = recheck.getByRole('button',{name:'Change handoff'})
  const replaceOffer = recheck.getByRole('button',{name:'Save handoff change'})
  await editOffer.click()
  await expect(recheck.getByLabel('Outcome date')).toHaveCount(0)
  await expect(replaceOffer).toBeDisabled()
  await recheck.getByLabel(/I reviewed this visit/).check()
  await replaceOffer.click()
  await expect(recheck).toContainText('Earlier task replaced on')
  await expect(recheck).not.toContainText('After reassignment only')
  await expect(editOffer).toHaveCount(1)
  await editOffer.click()
  await recheck.getByLabel(/I reviewed this visit/).check()
  await expect(replaceOffer).toBeDisabled()
  await recheck.getByLabel('Handoff after reassignment').selectOption({index:1})
  await expect(recheck.getByLabel(/I reviewed this visit/)).not.toBeChecked()
  await recheck.getByLabel(/I authorize this handoff to Demo colleague/).check()
  await expect(replaceOffer).toBeDisabled()
  await recheck.getByLabel(/I reviewed this visit/).check()
  await layoutFits(clinician)
  await recheck.getByRole('group',{name:'Change handoff'}).screenshot({path:info.outputPath('change-handoff.png')})
  await replaceOffer.click()
  await expect(recheck).toContainText('After reassignment only')
  await expect(editOffer).toHaveCount(1)
  await accounts.getByRole('button',{name:'Review departure for Demo specialist'}).click()
  const review = accounts.getByRole('region',{name:'Departure review for Demo specialist'})
  await expect(review.getByText('Assigned visits').locator('..').locator('dd')).toHaveText('1')
  await expect(review.getByText('Open rechecks written by this clinician').locator('..').locator('dd')).toHaveText('1')
  await expect(review.getByText('Of those, no eligible recipient').locator('..').locator('dd')).toHaveText('0')
  await expect(review).not.toContainText('Fictional Ivy')
  await expect(review).not.toContainText('amber')
  await expect(accounts.getByRole('button',{name:'Remove Demo specialist'})).toBeEnabled()
  await layoutFits(page)
  await review.screenshot({path:info.outputPath('departure.png')})
  const refreshReview = accounts.getByRole('button',{name:'Refresh departure review for Demo specialist'})
  await refreshReview.focus()
  await refreshReview.press('Enter')
  await expect(review.getByRole('status')).toContainText('Snapshot at')
  await expect(refreshReview).toBeFocused()
  await review.getByRole('button',{name:'Close departure review'}).click()
  await expect(accounts.getByRole('button',{name:'Review departure for Demo specialist'})).toBeFocused()
  await clinician.getByRole('button',{name:'Back to the day’s histories'}).click()
  const assignment=page.getByRole('combobox',{name:'Assignment',exact:true})
  const permission=page.getByRole('group',{name:'Review clinician assignment'})
  let assignments=0
  page.on('request',request=>{if(request.url().endsWith('/assignment') && request.method()==='PUT') assignments++})
  await assignment.selectOption({label:'Demo colleague'})
  await expect(permission).toContainText('Fictional Ivy')
  await expect(permission).toContainText('Demo specialist · account')
  await expect(permission).toContainText('Demo colleague · account')
  await expect(permission).toContainText('Private tasks can lose their only reader')
  await expect(permission).not.toContainText('amber')
  await layoutFits(page)
  await permission.screenshot({path:info.outputPath('assignment-review.png')})
  await permission.getByRole('button',{name:'Cancel change'}).click()
  await expect(assignment).toBeFocused()
  await expect(permission).toHaveCount(0)
  expect(assignments).toBe(0)
  // Send an obsolete version to the real server and exercise recovery.
  await page.route('**/visits/*/assignment',async route=>{
    const data=route.request().postDataJSON()
    expect(data.assignmentVersion).toBeTruthy()
    await route.continue({postData:JSON.stringify({...data,assignmentVersion:'stale'})})
  },{times:1})
  await assignment.selectOption({label:'Demo colleague'})
  const saveAssignment=permission.getByRole('button',{name:'Save clinician assignment'})
  await saveAssignment.click()
  await expect(page.getByRole('alert').filter({hasText:'This assignment has changed'})).toBeVisible()
  await expect(assignment).toBeDisabled()
  await page.getByRole('button',{name:'Refresh day list'}).click()
  await expect(assignment.locator('option:checked')).toHaveText('Demo specialist')
  const transferResponse=page.waitForResponse(r=>r.url().endsWith('/assignment') && r.request().method()==='PUT')
  await assignment.selectOption({label:'Demo colleague'})
  await saveAssignment.focus()
  await saveAssignment.press('Enter')
  expect((await transferResponse).status()).toBe(200)
  await expect(assignment.locator('option:checked')).toHaveText('Demo colleague')
  expect(assignments).toBe(2)
  const coverCtx=await browser.newContext({viewport:{width:360,height:800}})
  const coverPage=await coverCtx.newPage()
  await clinicSignIn(coverPage,coverLogin,coverPass,'Clinic')
  await coverPage.getByText('My assigned rechecks',{exact:true}).click()
  const coverList=coverPage.locator('.recheck-list')
  await expect(coverList).toContainText('Review fictional amber measurement')
  await expect(coverList).not.toContainText('violet')
  await coverPage.getByRole('button',{name:'Open assigned visit'}).click()
  await coverPage.getByText('Local rechecks for this visit',{exact:true}).click()
  await coverList.getByRole('button',{name:'Review task'}).click()
  await coverList.getByLabel(/I reviewed this visit/).check()
  const completeHandoff=coverList.getByRole('button',{name:'Mark completed'})
  await expect(completeHandoff).toBeDisabled()
  await coverList.getByLabel(/I checked the original task/).check()
  await coverList.getByLabel(/I reviewed this visit/).check()
  await layoutFits(coverPage)
  await coverPage.setViewportSize({width:320,height:640})
  await layoutFits(coverPage)
  // Keep the sticky notice and the whole task in frame for the operator guide.
  await coverPage.setViewportSize({width:320,height:1640})
  await coverList.evaluate(element=>element.scrollIntoView({block:'center',behavior:'instant'}))
  await coverList.screenshot({path:info.outputPath('handoff-recheck.png')})
  await coverPage.setViewportSize({width:320,height:640})
  // Let the server commit the accepted outcome, then lose just the reply.
  // Recovery must never perform a second task change.
  const checkRequests: string[] = []
  coverPage.on('request', request => {
    if (request.method()==='POST' && request.url().includes('/rechecks'))
      checkRequests.push(new URL(request.url()).pathname)
  })
  let submitted = ''
  await coverPage.route('**/api/encounters/*/rechecks',async route => {
    submitted = route.request().postDataJSON().requestId
    const committed = await route.fetch()
    expect(committed.status()).toBe(200)
    await route.abort('failed')
  },{times:1})
  await completeHandoff.click()
  await expect(coverList.getByRole('alert')).toContainText('Check the receipt')
  await expect(completeHandoff).toHaveCount(0)
  const lookup = coverPage.waitForRequest(request => request.url().endsWith('/rechecks/receipt'))
  await coverList.getByRole('button',{name:'Check saved change'}).click()
  expect(submitted).toBeTruthy()
  expect((await lookup).postDataJSON()).toEqual({requestId:submitted})
  await expect(coverList).toContainText('Your earlier change was saved')
  await expect(coverList).toContainText('Reviewed handoff from')
  await expect(coverList.getByRole('heading',{name:/Completed on/})).toHaveCount(1)
  expect(checkRequests).toEqual(['/api/encounters/'+id+'/rechecks','/api/encounters/'+id+'/rechecks/receipt'])
  await layoutFits(coverPage)
  await coverPage.setViewportSize({width:320,height:1800})
  await coverList.evaluate(element=>element.scrollIntoView({block:'center',behavior:'instant'}))
  await expect.poll(() => coverList.evaluate(element=>{
    const panel = element.getBoundingClientRect()
    return panel.top >= document.querySelector('#installation-guidance')!.getBoundingClientRect().bottom &&
      panel.bottom <= window.innerHeight
  })).toBe(true)
  await coverList.screenshot({path:info.outputPath('recheck-receipt.png')})
  await coverCtx.close()
  await clinician.getByText('Standalone evidence search · no history attached').click()
  await clinician.getByRole('textbox',{name:'Medical question',exact:true}).fill('hay fever')
  await clinician.getByRole('button',{name:'Search evidence'}).click()
  await expect(clinician.locator('.evidence-results')).toContainText('MedlinePlus')
  await expect(clinician.locator('.evidence-results')).not.toContainText('Fictional Ivy')
  await page.getByRole('button',{name:'Review rehearsal results'}).click()
  await expect(page.getByText(/1 visits · 1 started · 1 confirmed/)).toBeVisible()
  await page.getByText('Timed exercise and process comparison').click()
  await page.getByRole('button',{name:'Finish timed exercise'}).click()
  await expect(page.getByText(/Finished ·/)).toBeVisible()
  await page.getByText('Preview feedback fields',{exact:true}).click()
  const sheet=JSON.parse((await page.locator('.exercise-preview').textContent())!)
  expect(sheet.exercise.department).toBe('respiratory')
  expect(sheet.exercise.usualSeconds).toBe(720)
  expect(sheet.exercise.missing).toEqual(['integration'])
  expect(sheet.differenceSecondsPerConfirmedVisit).toBeCloseTo(sheet.meanSecondsToLastConfirmedUpdate-720)
  expect(JSON.stringify(sheet)).not.toContain('Fictional Ivy')
  const file=page.waitForEvent('download')
  await page.getByRole('button',{name:'Download local report'}).click()
  const local=JSON.parse(await readFile((await (await file).path())!,'utf8'))
  expect(local.simulation).toBe(true)
  expect(local.exercise).toEqual(sheet.exercise)
  expect(local).toEqual(sheet)
  expect(await readFile((await (await file).path())!,'utf8')).toBe(await page.locator('.exercise-preview').textContent())
  // Simulate a concurrent registration while leaving the exercise and
  // elapsed time identical. A second click must show the new preview first.
  const unexpected: string[] = []
  page.on('download', d => unexpected.push(d.suggestedFilename()))
  await page.route('**/api/evaluation',async route => {
    const response = await route.fetch()
    const current = await response.json()
    await route.fulfill({response,json:{...current,visits:current.visits+1}})
  }, {times:1})
  await page.getByRole('button',{name:'Download local report'}).click()
  await expect(page.getByRole('alert').filter({hasText:'No file was saved'})).toBeVisible()
  expect(JSON.parse((await page.locator('.exercise-preview').textContent())!).visits).toBe(sheet.visits+1)
  await page.getByRole('button',{name:'Review rehearsal results'}).click()
  await expect(page.getByText(/1 visits · 1 started · 1 confirmed/)).toBeVisible()
  expect(unexpected).toEqual([])
  await page.getByText('Reset fictional clinic',{exact:true}).click()
  await page.getByLabel('Type RESET').fill('RESET')
  await page.getByRole('button',{name:'Erase fictional clinic'}).click()
  await expect(page.getByRole('button',{name:'Sign in',exact:true})).toBeVisible()
  await enter(page)
  expect(await (await page.request.get('/api/encounters')).json()).toEqual(personal)
  expect((await clinician.request.get('/api/clinic/day')).status()).toBe(401)
  expect((await reception.request.get('/api/clinic/day')).status()).toBe(401)
  await staffCtx.close()
  await phone.close()
  await clinCtx.close()
})

test('Front desk recovers one saved visit and clears outdated day and name results', async ({page},info)=>{
  await enter(page)
  await page.getByRole('button',{name:'Evaluate healthctl'}).click()
  await page.getByRole('button',{name:'Enter fictional clinic'}).click()
  const desk=page.getByRole('region',{name:'Front desk'})
  const day=page.getByRole('region',{name:'Visits for the day'})
  const name='Fictional Maple'
  await desk.getByLabel('Person’s name').fill(name)
  let saved=''
  await page.route('**/api/clinic/visits',async route=>{
    const response=await route.fetch()
    expect(response.ok()).toBe(true)
    saved=(await response.json()).visitId
    await route.abort('failed')
  },{times:1})
  await desk.getByRole('button',{name:'Register and start visit'}).click()
  const retry=desk.getByRole('region',{name:'Check the visit'})
  await expect(retry).toContainText(name)
  await expect(desk.getByRole('button',{name:'Register and start visit'})).toBeDisabled()
  const order=await retry.evaluate(panel=>Array.from(panel.children,child=>{
    const rect=child.getBoundingClientRect()
    return {top:rect.top,bottom:rect.bottom,width:rect.width}
  }))
  expect(order).toHaveLength(3)
  for (const index of [1,2]) {
    expect(order[index].top).toBeGreaterThanOrEqual(order[index-1].bottom)
    expect(order[index].width).toBeGreaterThan(155)
  }
  await retry.screenshot({path:info.outputPath('visit-retry.png')})
  const receipt=page.waitForResponse(r=>r.url().endsWith('/api/clinic/visits'))
  await retry.getByRole('button',{name:'Check or complete this visit'}).click()
  const recovered=await (await receipt).json()
  expect(recovered.visitId).toBe(saved)
  expect(recovered.alreadyCreated).toBe(true)
  expect(Object.keys(recovered).sort()).toEqual(['alreadyCreated','day','patientId','visitId'])
  await expect(desk.getByText(/Visit already saved/)).toBeVisible()
  await expect(page.locator('.visit-link,.visit-qr')).toHaveCount(0)
  const rows=day.getByRole('row',{name:/Fictional Maple/})
  await expect(rows).toHaveCount(1)
  await rows.getByRole('button',{name:/New link/}).click()
  await expect(day.locator('.visit-qr')).toBeVisible()
  await expect(day.getByRole('button',{name:'Refresh'})).toBeEnabled()
  const date=day.getByLabel('Day (UTC)')
  const current=await date.inputValue()
  const earlier='2001-01-09'
  // A slow reply for the original day must not reinsert a visit or its
  // credential under an empty day, even if it arrives last.
  let release!:()=>void
  const hold=new Promise<void>(resolve=>{release=resolve})
  let ready!:()=>void
  const received=new Promise<void>(resolve=>{ready=resolve})
  await page.route('**/api/clinic/day?date='+current,async route=>{
    const response=await route.fetch()
    ready()
    await hold
    await route.fulfill({response})
  },{times:1})
  await day.getByRole('button',{name:'Refresh'}).click()
  await received
  const late=page.waitForResponse(r=>r.url().endsWith('/clinic/day?date='+current))
  try {
    await date.fill(earlier)
    await expect(day.getByText('No visits on this day.')).toBeVisible()
    await expect(day.locator('.visit-qr')).toHaveCount(0)
  } finally {release()}
  await late
  await expect(rows).toHaveCount(0)
  await page.route('**/api/clinic/day?date='+current,route=>route.abort(),{times:1})
  await date.fill(current)
  await expect(day.getByRole('alert')).toContainText('refresh the visit list')
  await expect(day.getByText('No visits on this day.')).toHaveCount(0)
  await day.getByRole('button',{name:'Refresh'}).click()
  await expect(rows).toHaveCount(1)
  await page.route('**/api/clinic/registrations/search',route=>{
    expect(route.request().method()).toBe('POST')
    expect(route.request().postDataJSON()).toEqual({query:'Maple'})
    return route.abort()
  },{times:1})
  await desk.getByLabel('Search by name or record number').fill('Maple')
  await expect(desk.getByText(/Registration list unavailable/)).toBeVisible()
  await expect(desk.getByRole('button',{name:/Start visit for/})).toHaveCount(0)
  await desk.getByRole('button',{name:'Reload registrations'}).click()
  await expect(desk.getByRole('button',{name:/Start visit for/})).toHaveCount(1)
  let unblock!:()=>void
  const slow=new Promise<void>(resolve=>{unblock=resolve})
  let fetched!:()=>void
  const first=new Promise<void>(resolve=>{fetched=resolve})
  await page.route('**/api/clinic/registrations/search',async route=>{
    const response=await route.fetch()
    fetched()
    await slow
    await route.fulfill({response})
  },{times:1})
  const find=desk.getByLabel('Search by name or record number')
  await find.fill('Map')
  await first
  const oldList=page.waitForResponse(r=>r.url().endsWith('/registrations/search') && r.request().postDataJSON().query==='Map')
  try {
    await find.fill('unrelated')
    await expect(desk.getByText('No matching records.')).toBeVisible()
  } finally {unblock()}
  await oldList
  await expect(desk.getByRole('button',{name:/Start visit for/})).toHaveCount(0)
  await layoutFits(page)
  await page.getByText('Reset fictional clinic',{exact:true}).click()
  await page.getByLabel('Type RESET').fill('RESET')
  await page.getByRole('button',{name:'Erase fictional clinic'}).click()
  await expect(page.getByRole('button',{name:'Sign in',exact:true})).toBeVisible()
})

test('Preview removes planted identifiers locally and invalidates on edit', async ({page},info)=>{
  await enter(page)
  await configure(page,'compatible','fixture-ok')
  await page.getByRole('button',{name:'New encounter',exact:true}).click()
  const field = page.getByLabel('Chief concern')
  await field.fill('Call ९८७६५ ४३२१०. My fictional reading is 5.4 mg/dL. PAN ABCDF5432P')
  await page.getByRole('button',{name:'Preview masked text'}).click()
  const preview=page.locator('.disclosure-text')
  await expect(preview).toHaveText('Call ⟦private⟧. My fictional reading is 5.4 mg/dL. PAN ⟦private⟧')
  await page.locator('.disclosure').screenshot({path:info.outputPath('privacy-preview.png')})
  await field.fill('ABHA number: 00  ০১২৩  4567  ೬೭೮೯ · Total 1000 g · DOB July 14, 1989 · ૧૨૦/૮૦ mmHg')
  await expect(preview).toHaveCount(0)
  await page.getByRole('button',{name:'Preview masked text'}).click()
  await expect(preview).toHaveText('⟦private⟧ · Total 1000 g · ⟦private⟧ · ૧૨૦/૮૦ mmHg')
  await page.locator('.disclosure').screenshot({path:info.outputPath('regional-privacy.png')})
  await field.fill('Replaced with a different question')
  await expect(preview).toHaveCount(0)
  await layoutFits(page)
})

test('Household profile requires authority, switches journals and deletes separately', async ({page},info)=>{
  await enter(page)
  const personal=await (await page.request.get('/api/encounters')).json()
  await page.getByText('Household profiles',{exact:true}).click()
  await page.getByLabel('Profile name').fill('Fictional Tess')
  await page.getByLabel('Your name as carer').fill('Fictional Pat')
  await page.getByLabel('Your relationship').fill('sister')
  const add = page.getByRole('button',{name:'Add household profile'})
  await expect(add).toBeDisabled()
  await page.getByLabel('I have permission to manage').check()
  await add.click()
  await page.getByRole('button',{name:'Open profile for Fictional Tess'}).click()
  await expect(page.getByText('Recording for Fictional Tess')).toBeVisible()
  await expect(page.getByRole('link',{name:'Clinic',exact:true})).toHaveCount(0)
  await page.getByRole('region',{name:'Current household profile'}).screenshot({path:info.outputPath('household.png')})
  await configure(page,'demo')
  const id=await start(page)
  const record=await (await page.request.get('/api/encounters/'+id)).json()
  expect(record.answeredBy).toBe('Fictional Pat (sister)')
  await page.getByRole('button',{name:'Return to my journal'}).click()
  await page.getByText('Household profiles',{exact:true}).click()
  expect((await page.request.get('/api/encounters/'+id)).status()).toBe(404)
  await page.getByRole('button',{name:'Remove profile for Fictional Tess'}).click()
  await page.getByLabel('Type DELETE for Fictional Tess').fill('DELETE')
  await page.getByRole('button',{name:'Erase profile and records'}).click()
  await expect(page.getByText('Fictional Tess',{exact:true})).toHaveCount(0)
  expect(await (await page.request.get('/api/encounters')).json()).toEqual(personal)
  await layoutFits(page)
})

test('Medicine choices stay optional, survive export and clear on edits', async ({page}, info)=>{
  await enter(page)
  await configure(page, 'compatible', 'fixture-ok')
  await start(page, {concern: 'Synthetic interview about a change ' + info.project.name + ' ' + randomUUID(), age:42})
  await page.getByRole('button',{name:'Show answer choices'}).click()
  await page.getByRole('button',{name:'Yesterday',exact:true}).click()
  await page.getByRole('button',{name:'Save answer'}).click()
  await page.getByRole('button',{name:'Add a medicine or supplement'}).click()
  const entry = page.getByRole('group',{name:'Entry 1'})
  const words = 'Example Orchid Amber'
  await entry.getByLabel('Name').fill(words)
  const choice=entry.getByLabel('Product match')
  await expect(choice).toHaveValue('')
  await expect(entry.getByText('Which composition is on the strip or box?')).toBeVisible()
  await choice.selectOption({index:1})
  await entry.getByLabel('Name').fill(words+' ')
  await expect(choice).toHaveValue('')
  await choice.selectOption({index:2})
  await page.getByRole('button',{name:'Add another'}).click()
  const other=page.getByRole('group',{name:'Entry 2'})
  await other.getByLabel('Name').fill('Example Orchid Indigo')
  await other.getByLabel('Product match').selectOption('unknown')
  await layoutFits(page)
  await entry.screenshot({path:info.outputPath('medicine.png')})
  await page.getByRole('button',{name:'Save answer'}).click()
  await expect(page.getByRole('heading',{name:'What allergies do you know you have?'})).toBeVisible()
  const report=await grabReport(page)
  expect(report.facts).toContainEqual(expect.objectContaining({quote:'Name: '+words+'.',medicine:expect.objectContaining({status:'selected',productId:'demo050'})}))
  expect(report.facts).toContainEqual(expect.objectContaining({quote:'Name: Example Orchid Indigo.',medicine:expect.objectContaining({status:'uncertain'})}))
  await expect(page.getByText(/Matched by user from Fictional training dictionary/).first()).toBeVisible()
  await remove(page)
})

test('Staged literature needs a rights review and withdrawal removes it from search',async({page},info)=>{
  await enter(page)
  const id='fictional-'+randomUUID()
  const topic='example river '+id.slice(-8)
  const pack={
    id,version:'one',title:id,
    access:{audience:'personal',kind:'licensed',attribution:'Fictional exercise',jurisdiction:'IN',until:'2099-01-01',index:true,display:true,model:false,redistribute:false},
    passages:[{id:'excerpt',title:'Synthetic example',section:'Fictional passage',text:'The fictional marker is amber.',publisher:'Imaginary reference library',url:'https://example.org/source',published:'2025-01',verified:'2026-01',population:'Training exercises',limitations:'Synthetic examples only',rights:'Exercise only',rightsUrl:'https://example.org/rights',reviewStatus:'unreviewed_for_application',topics:[topic]}],
  }
  const manage=async()=>{
    await page.getByRole('button',{name:'Model settings',exact:true}).click()
    await page.getByText('Evidence collections and rights',{exact:true}).click()
  }
  await manage()
  await page.getByLabel(/Licensed collection pack/).fill(JSON.stringify(pack))
  await page.getByLabel(/I have verified the rights/).check()
  await page.getByRole('button',{name:'Stage collection for review'}).click()
  const row=page.locator('.history-row').filter({hasText:id})
  await expect(row).toContainText('quarantined')
  await page.getByLabel('Reason for a collection status change').fill('Fictional operator reviewed example wording and terms.')
  const activate=row.getByRole('button',{name:'Activate collection version'})
  await expect(activate).toBeDisabled()
  await row.getByRole('button',{name:'Inspect staged passages'}).click()
  await expect(row).toContainText('The fictional marker is amber.')
  await activate.click()
  await expect(row).toContainText('· active ·')
  const search=async()=>{
    await page.getByRole('button',{name:'Medical evidence',exact:true}).click()
    await page.getByRole('textbox',{name:'Medical question',exact:true}).fill(topic)
    await page.getByRole('button',{name:'Search evidence'}).click()
  }
  await search()
  await expect(page.getByText('The fictional marker is amber.')).toBeVisible()
  await page.getByText('How these passages were found').click()
  await expect(page.locator('.retrieval')).toContainText('local lexical fallback')
  await layoutFits(page)
  await page.locator('.evidence-results').screenshot({path:info.outputPath('reference.png')})
  await manage()
  await page.getByLabel('Reason for a collection status change').fill('Fictional rights removed.')
  await row.getByRole('button',{name:'Withdraw collection version'}).click()
  await expect(row).toContainText('withdrawn')
  await search()
  await expect(page.getByText('No supporting passage found',{exact:true})).toBeVisible()
})

test('Clinic mode: delegated roles have separate tools and no clinical record access', async ({page},info) => {
  await enter(page)
  const tag = randomUUID().slice(0,8)
  const secret = 'Synthetic-' + randomUUID()
  const id = 'scope-' + tag
  const pack = {
    id, version:'one', title:id,
    access:{audience:'clinic',kind:'institutional',attribution:'Fictional exercise',jurisdiction:'IN',until:'2099-01-01',index:true,display:true,model:false,redistribute:false},
    passages:[{id:'excerpt',title:'Synthetic example',section:'Fictional passage',text:'The fictional library is violet.',publisher:'Fictional publisher',url:'https://example.org/source',published:'2025-01',verified:'2026-01',population:'Training exercises',limitations:'Synthetic examples only',rights:'Exercise only',rightsUrl:'https://example.org/rights',reviewStatus:'unreviewed_for_application',topics:['fictional library']}],
  }
  await page.getByRole('button',{name:'Model settings',exact:true}).click()
  await page.getByText('Evidence collections and rights',{exact:true}).click()
  await page.getByLabel(/Licensed collection pack/).fill(JSON.stringify(pack))
  await page.getByLabel(/I have verified the rights/).check()
  await page.getByRole('button',{name:'Stage collection for review'}).click()
  const row = page.locator('.history-row').filter({hasText:id})
  await expect(row).toContainText('quarantined')
  await page.goto('/clinic')
  const accounts = page.getByRole('region', {name:'Staff and clinician accounts'})
  const roles = [['operator','Account administration'],['clinical_lead','Clinic evidence review'],['auditor','Access log']]
  for (const [role] of roles) {
    await accounts.getByLabel('Name shown').fill('Fictional '+role)
    await accounts.getByLabel('Username').fill(role+tag)
    await accounts.getByLabel('Password (at least 12 characters)').fill(secret)
    await accounts.getByLabel('Kind of account').selectOption(role)
    await accounts.getByRole('button', {name:'Add account'}).click()
    await expect(accounts.getByText(new RegExp(role+tag))).toBeVisible()
  }
  for (const [role, heading] of roles) {
    await page.getByRole('button',{name:'Sign out'}).click()
    await expect(page.getByRole('button',{name:'Sign in',exact:true})).toBeVisible()
    await clinicSignIn(page,role+tag,secret,heading)
    await expect(page.getByRole('heading',{name:'Visits for the day'})).toHaveCount(0)
    for (const path of ['/api/encounters','/api/clinic/day','/api/settings'])
      expect((await page.request.get(path)).status()).toBe(403)
    if (role==='operator') {
      await expect(page.getByLabel('Kind of account').locator('option')).toHaveText(['Front desk','Measurements only'])
      await page.getByText('Readiness and operations',{exact:true}).click()
      await page.getByRole('button',{name:'Check installation'}).click()
      await expect(page.getByRole('heading',{name:'Current demand'})).toBeVisible()
      const limits = page.getByRole('region', {name:'Daily model request limits'})
      await expect(limits).toContainText('Read only.')
      await expect(limits.getByText('Change connection test limit', {exact:true})).toHaveCount(0)
    } else if (role==='clinical_lead') {
      await expect(page.getByLabel(/Licensed collection pack/)).toHaveCount(0)
      await page.getByLabel('Reason for a collection status change').fill('Fictional approval.')
      const activate = row.getByRole('button',{name:'Activate collection version'})
      await expect(activate).toBeDisabled()
      await row.getByRole('button',{name:'Inspect staged passages'}).click()
      await expect(row).toContainText('The fictional library is violet.')
      await activate.click()
      await expect(row).toContainText('· active ·')
      await expect(page.getByLabel('Reason for a collection status change')).toHaveValue('')
      await page.getByLabel('Reason for a collection status change').fill('Fictional withdrawal.')
      await row.getByRole('button',{name:'Withdraw collection version'}).click()
      await expect(row).toContainText('withdrawn')
    } else {
      await page.getByText('Check audit integrity and export',{exact:true}).click()
      await page.getByRole('button',{name:'Verify audit history'}).click()
      await expect(page.getByText(/Verified through event/)).toBeVisible()
    }
    await layoutFits(page)
    await page.evaluate(() => window.scrollTo(0, 0))
    await guidanceVisible(page)
    await page.screenshot({path:info.outputPath(role+'.png')})
  }
})

test('Continuous personal visit from report to interrupted answer, source correction and new export', async ({context, page: firstTab}, info) => {
  await enter(firstTab)
  await configure(firstTab, 'compatible', 'fixture-journey')
  const concern = 'It burns when I urinate.'
  const id = await start(firstTab,{concern, age:34, reportFirst:true})
  const selected = 'Leukocyte esterase'
  await pasteReport(firstTab, [
    'Patient name: DO-NOT-DISCLOSE','Test | Result | Collected',
    selected+' | Trace | 2026-10-09','EXCLUDED-SAMPLE | 20 | 2026-10-09',
  ].join('\n'), 'unknown', 'Check the selected fictional sample')
  const passage = firstTab.locator('.passage-card').filter({hasText:selected})
  await expect(passage.getByRole('button',{name:'Review entry'})).toBeDisabled()
  await firstTab.getByLabel('Report belongs to').selectOption('self')
  await passage.getByRole('button',{name:'Review entry'}).click()
  const printed=passage.getByLabel('Result as printed')
  await printed.fill('Tracc')
  await printed.fill('Trace')
  await passage.getByLabel('Specimen collection date').fill('2026-10-09')
  await passage.getByLabel('I’m unsure of this transcription').uncheck()
  await passage.getByRole('button',{name:'Confirm transcription'}).click()
  await passage.getByLabel('Select for model').check()
  await firstTab.getByRole('button',{name:'Preview selected extracts (1)'}).click()
  const preview=firstTab.locator('.source-workspace .preview-box')
  await expect(preview).toContainText('Trace')
  await expect(preview).not.toContainText(/Tracc|EXCLUDED-SAMPLE|DO-NOT-DISCLOSE/)
  await preview.getByRole('checkbox').check()
  await preview.getByRole('button',{name:'Approve selected extracts'}).click()
  await firstTab.getByRole('button',{name:'Continue to interview'}).click()
  await firstTab.getByText('Why this question?',{exact:true}).click()
  await firstTab.getByRole('button',{name:'Open the report passage'}).click()
  await expect(passage).toBeFocused()
  await openSection(firstTab,'Interview')
  await firstTab.getByRole('button',{name:'Show answer choices'}).click()
  await firstTab.getByRole('button',{name:'Before the sample',exact:true}).click()
  await firstTab.getByRole('button',{name:'Save answer'}).click()
  await expect(firstTab.getByRole('status').filter({hasText:'Preparing your next interview question'})).toContainText('fixture-journey')
  const path='/api/encounters/'+id
  const pending=await (await firstTab.request.get(path)).json()
  expect(pending.pending).toBe('interview')
  const replies=(data:{answers:{text:string;id:string}[]})=>data.answers.filter(a=>a.text==='Before the sample')
  expect(replies(pending)).toHaveLength(1)
  const url=firstTab.url()
  const page=await context.newPage()
  await firstTab.close()
  await page.setViewportSize({width:360,height:800})
  let release!: () => void
  const responseGate = new Promise<void>(done=>{release=done})
  await page.route('**'+path, async route=>{
    const response=await route.fetch()
    await responseGate
    await route.fulfill({response})
  }, {times:1})
  const journalLoaded = page.waitForResponse(r=>new URL(r.url()).pathname==='/api/encounters')
  await page.goto(url)
  try {
    await journalLoaded
    await expect(page.getByRole('status').filter({hasText:'Opening saved visit'})).toBeVisible()
    await expect(page.getByRole('button',{name:new RegExp(concern)})).toHaveCount(0)
    await expect(page.getByRole('button',{name:'New encounter',exact:true})).toHaveCount(0)
  } finally {
    release()
  }
  await reopen(page,concern,id)
  await expect(page.getByRole('heading',{name:'What medicines or supplements do you take?'})).toBeVisible({timeout:15000})
  await layoutFits(page)
  const saved=await (await page.request.get(path)).json()
  expect(replies(saved)).toEqual(replies(pending))
  expect(saved.turns).toHaveLength(1)
  await finishBackground(page)
  await page.getByRole('button',{name:'Review my history',exact:true}).click()
  await reviewAndAssess(page)
  await expect(page.getByRole('heading',{name:'Urinary irritation',exact:true})).toBeVisible()
  await expect(page.getByRole('listitem').filter({hasText:/^Additional clinical information is needed\.$/})).toBeVisible()
  const first=await grabReport(page)
  expect(first.id).toBe(id)
  expect(first.assessments.at(-1).items[0].supporting).toContain(first.reportReviews[0].factId)
  await openSection(page,'Topics')
  const source=page.locator('.screen-encounter .evidence li').filter({hasText:selected})
  await source.getByRole('button',{name:'View source'}).first().click()
  await expect(page.locator('.passage-card').filter({hasText:selected})).toBeFocused()
  await openSection(page,'History review')
  await page.getByRole('button',{name:'Correct finding: Burning with urination'}).click()
  const correction='My father reported burning with urination.'
  await page.getByLabel('Corrected wording').fill(correction)
  await page.getByLabel('Whose history?').selectOption('family')
  await page.getByRole('button',{name:'Save correction'}).click()
  await expect(page.locator('.screen-encounter')).toContainText('The earlier topics are outdated')
  await reviewAndAssess(page)
  await expect(page.getByRole('heading',{name:'More information is needed before topics can be suggested'})).toBeVisible()
  const next=await grabReport(page)
  expect(next.assessments[0]).toEqual(first.assessments[0])
  expect(next.historyRevision).toBeGreaterThan(first.historyRevision)
  expect(next.assessments.at(-1).historyRevision).toBe(next.historyRevision)
  const prior=first.facts.find((f:{concept:string})=>f.concept==='Burning with urination')
  expect(next.facts).toEqual(expect.arrayContaining([
    expect.objectContaining({id:prior.id,active:false,subject:'self'}),
    expect.objectContaining({supersedes:prior.id,active:true,subject:'family',quote:correction}),
  ]))
  for (const text of [concern,correction]) expect(next.answers.find((a:{text:string})=>a.text===text)?.createdAt).toBeTruthy()
  const saving=page.waitForEvent('download')
  await page.getByRole('button',{name:'Save history with sources (v2)'}).click()
  const report=JSON.parse(await readFile((await (await saving).path())!,'utf8'))
  expect(report.exportVersion).toBe('clinical-history/2')
  expect(report.id).toBe(id)
  expect(report.assessments).toEqual(next.assessments)
  await page.getByRole('button',{name:'Clinician brief',exact:true}).click()
  await expect(page.locator('.screen-encounter article.brief')).toContainText(correction)
  await page.screenshot({path:info.outputPath('revised-brief.png')})
  await openSection(page,'Follow-up')
  const note='Reviewed the fictional sample and corrected the family history.'
  await page.getByLabel('Outcome date').fill('2026-11-20')
  await page.getByLabel('What happened?').fill(note)
  await page.getByRole('button',{name:'Save follow-up'}).click()
  await expect(page.locator('.history-row').filter({hasText:note})).toBeVisible()
  await page.reload()
  await reopen(page,concern,id)
  const returnedSource = await grabReport(page)
  expect(returnedSource.outcomes).toHaveLength(1)
  const family = returnedSource.facts.find((f:{active:boolean;quote:string})=>f.active && f.quote===correction)
  expect(family).toMatchObject({subject:'family',confirmed:true})
  // A slow workspace refresh must not consume the first navigation click.
  let releaseJournal!: () => void
  const gate = new Promise<void>(resolve=>{releaseJournal=resolve})
  await page.route('**/api/encounters',async route=>{
    await gate
    await route.continue()
  },{times:1})
  const goBack = page.getByRole('button',{name:'Start a return visit'})
  try {
    await page.getByRole('button',{name:'Pause and return'}).click()
    await expect(goBack).toBeDisabled()
    await expect(page.getByRole('button',{name:'New encounter',exact:true})).toBeDisabled()
    await expect(page.getByRole('button',{name:'Start with a report',exact:true})).toBeDisabled()
    await page.locator('.journal-hero').screenshot({path:info.outputPath('journal-refresh.png')})
  } finally {
    releaseJournal()
  }
  await expect(goBack).toBeEnabled()
  await goBack.click()
  await page.getByLabel('Chief concern').fill('Fictional return after a check-up')
  await page.getByLabel('What question do you want this visit to answer?').fill('What has changed since that visit?')
  await page.getByLabel('Interview length').selectOption('short')
  await page.getByRole('combobox',{name:'Earlier visit',exact:true}).selectOption(id)
  const priorReport = page.getByRole('checkbox',{name:/Leukocyte esterase/})
  await expect(priorReport).toBeVisible()
  await expect(priorReport).not.toBeChecked()
  const entry = page.getByRole('combobox',{name:/My father reported burning.*Family history/i})
  await expect(entry).toHaveValue('')
  await expect(page.getByRole('combobox',{name:/burning.*Personal history/i})).toHaveCount(0)
  const include = page.getByLabel('Include my selections')
  await entry.selectOption('changed')
  await page.getByLabel('What changed?').fill('Temporary note to discard')
  await include.check()
  await entry.selectOption('still_applies')
  await expect(include).not.toBeChecked()
  await include.check()
  await priorReport.check()
  await expect(include).not.toBeChecked()
  await priorReport.uncheck()
  await include.check()
  await layoutFits(page)
  await entry.scrollIntoViewIfNeeded()
  await page.screenshot({path:info.outputPath('return-selection.png')})
  await page.getByLabel('Age in years').fill('34')
  for (const name of ['Is the concern related to pregnancy?', 'Are you reporting a possible emergency right now?']) {
    await page.getByRole('group',{name}).getByLabel('No',{exact:true}).check()
  }
  await page.getByLabel('I understand the experimental-use notice').check()
  const creation = page.waitForResponse(r=>new URL(r.url()).pathname==='/api/encounters' && r.request().method()==='POST')
  await page.getByRole('button',{name:'Start interview',exact:true}).click()
  const response = await creation
  expect(response.ok()).toBeTruthy()
  const revisit = await response.json()
  expect(revisit.id).not.toBe(id)
  expect(revisit.returnSource).toBe(id)
  expect(revisit.facts).toHaveLength(1)
  expect(revisit.facts[0]).toMatchObject({subject:'family',quote:correction,confirmed:false,
    origin:{encounterId:id, factId:family.id, reconciliationStatus:'still_applies', historyRevision:family.historyRevision}})
  expect(revisit.documents || []).toHaveLength(0)
  expect(revisit.reportReviews || []).toHaveLength(0)
  for (const text of [selected,note,'EXCLUDED-SAMPLE','Temporary note to discard']) expect(JSON.stringify(revisit)).not.toContain(text)
  await expect(page.getByRole('heading',{name:'A quick safety check'})).toBeVisible()
  await page.getByRole('button',{name:'No, nothing new or worse'}).click()
  await expect(page.getByRole('heading',{name:/What has changed since your last visit/})).toBeVisible()
  await openSection(page,'History review')
  await expect(page.locator('.screen-encounter')).toContainText(correction)
  await expect(page.getByText('Preparing your history for review',{exact:true})).toHaveCount(0)
  await confirmHistory(page)
  await expect(page.getByRole('checkbox',{name:/I understand these limits/})).not.toBeChecked()
  const returned = await grabReport(page)
  expect(returned.confirmedRevision).toBe(returned.historyRevision)
  expect(returned.facts).toContainEqual(expect.objectContaining({subject:'family',quote:correction,confirmed:true}))
  expect(returned.assessments).toHaveLength(0)
  const original = await (await page.request.get(path)).json()
  expect(original.revision).toBe(returnedSource.revision)
  expect(original.assessments).toEqual(returnedSource.assessments)
  expect(original.outcomes).toEqual(returnedSource.outcomes)
  await remove(page)
  await page.goto('/encounters/'+id)
  await reopen(page,concern,id)
  await remove(page)
})
