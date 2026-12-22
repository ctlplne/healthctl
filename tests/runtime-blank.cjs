// Negative control for the disposable runtime observer. No application URL,
// application data, installed profile or external origin is supplied here.
const assert = require('node:assert/strict')
const engine = process.env.QA_RECORD_BROWSER || 'chromium'
assert.ok(['chromium', 'firefox', 'webkit'].includes(engine))
const driver = engine === 'chromium' ? require('playwright') : require('/qa-engines/node_modules/playwright')

;(async () => {
  const browser = await driver[engine].launch(engine === 'chromium' ? {
    executablePath: process.env.QA_BLANK_SHELL === '1'
      ? '/ms-playwright/chromium_headless_shell-1193/chrome-linux/headless_shell'
      : '/ms-playwright/chromium-1193/chrome-linux/chrome',
    args: process.env.QA_LOCAL_RESOLVER === '1'
      ? ['--host-resolver-rules=MAP * ~NOTFOUND, EXCLUDE 127.0.0.1, EXCLUDE localhost']
      : [],
  } : {})
  try {
    console.log('Blank browser',engine,browser.version())
    const page = await browser.newPage(engine==='chromium'?{}:{viewport:{width:360,height:800}})
    let requests = 0
    page.on('request', () => requests++)
    await page.goto('about:blank')
    await page.waitForTimeout(5000)
    console.log('blank page requests', requests)
    assert.equal(requests, 0)
  } finally {
    await browser.close()
  }
})()
