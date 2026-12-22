// Sent on stdin to the staged Playwright container in a loopback-only namespace.
const assert = require('node:assert/strict')
const supplemental = !!process.env.QA_RECORD_BROWSER
const engine = process.env.QA_RECORD_BROWSER || 'chromium'
assert.ok(['chromium', 'firefox', 'webkit'].includes(engine))
const driver = engine === 'chromium' ? require('playwright') : require('/qa-engines/node_modules/playwright')
const base = process.env.CLINICAL_E2E_URL
const phase = process.env.STEP
const digest = id => require('node:crypto').createHash('sha256').update(id).digest('hex')
let stage = 'startup'
;(async()=>{
  const browser = await driver[engine].launch(engine === 'chromium'
    ? {executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH} : {})
  if (supplemental) console.log('Record browser',engine,browser.version())
  try {
    const page=await browser.newPage(supplemental?{viewport:{width:360,height:800}}:{})
    let external=0
    page.on('request', r => {
      const u=new URL(r.url())
      if (u.protocol.startsWith('http') && u.origin!==base) external++
    })
    await page.goto(base)
    await page.getByLabel('Username',{exact:true}).waitFor()
    let csrf=''
    async function api(path,body) {
      const res=await page.request.fetch(base+'/api'+path,{method:body?'POST':'GET',data:body,
        headers:{Origin:base,'X-CSRF-Token':csrf}})
      assert.ok(res.ok(),path+' returned '+res.status())
      assert.equal(res.headers()['cache-control'],'no-store')
      const obj=await res.json()
      if(obj.csrf)csrf=obj.csrf
      return obj
    }
    stage='login'
    const account={username:'synthetic-owner',password:process.env.CLINICAL_E2E_PASSWORD}
    let session=await api('/login',account)
    if(phase==='restore'){
      stage='reconcile'
      assert.ok(session.restoreReview)
      await api('/installation/reconciled',{deletions:true,accounts:true,retention:true})
      session=await api('/login',account)
    }
    assert.equal(!!session.restoreReview,false)
    stage='diary'
    const item='Loopback synthetic record · preserved'
    if(phase==='source')await api('/diary',{id:require('node:crypto').randomBytes(16).toString('hex'),onset:'2025-01-13T07:05:00Z',text:item})
    const marker='Synthetic observation after offline update'
    if(phase==='upgrade')await api('/diary',{id:require('node:crypto').randomBytes(16).toString('hex'),onset:'2025-01-14T07:05:00Z',text:marker})
    const entries=await api('/diary')
    assert.equal(entries.filter(d=>d.text===item).length,1)
    if(process.env.SNAPSHOT){
      const post=process.env.SNAPSHOT==='after'
      assert.equal(entries.filter(d=>d.text===marker).length,post?1:0)
      const version=(await api('/qualification')).validation.validatorVersion
      assert.match(version,/^validator-[0-9]+$/)
      console.log('PASS snapshot', process.env.SNAPSHOT,version,'and exact entry counts')
    }
    if(phase==='reachable'||phase==='outage'){
      const config=(await api('/settings')).provider
      const probe=await page.request.post(base+'/api/settings/test',{
        data:{provider:{kind:'compatible',endpoint:'http://127.0.0.1:8090/v1',model:'fixture-ok',structured:'auto'}},
        headers:{Origin:base,'X-CSRF-Token':csrf},
      })
      assert.equal(probe.status(),phase==='reachable'?200:422)
      assert.deepEqual((await api('/settings')).provider,config)
      assert.equal((await api('/diary')).filter(d=>d.text===marker).length,1)
      console.log('PASS loopback fixture',phase,'saved destination unchanged and diary readable')
    }
    const voice=await api('/voice')
    assert.ok(!voice.local&&!voice.openai&&!voice.chatgptPlan)
    stage='journal'
    await page.reload()
    await page.getByRole('heading',{name:'Encounter journal'}).waitFor()
    if (supplemental) {
      await visit(page,api)
      await research(page)
    }
    stage='cache'
    assert.equal(await page.evaluate(async()=> (await caches.keys()).length),0)
    assert.equal(external,0)
    console.log('PASS',phase,'diary, model-free state, local assets, no external page requests, empty Cache Storage')
  } finally { await browser.close() }
})().catch(err=>{
  const reason=['AssertionError','TimeoutError','TypeError'].includes(err.name)?err.name:'Error'
  const line=Number(/\[stdin\]:(\d+):/.exec(err.stack||'')?.[1]||0)
  console.error('VISIT_FAILURE',stage,reason,line)
  process.exitCode=1
})

// Leave a real, corrected fictional visit for the independent search. Verify
// the request body and absence of attached history after each restart too.
async function research(page) {
  stage='research'
  const navigation = page.getByRole('navigation',{name:'Workspace'})
  await navigation.getByRole('button',{name:'Medical evidence',exact:true}).click()
  const field = page.getByRole('textbox',{name:'Medical question',exact:true})
  await field.waitFor()
  assert.equal(await field.inputValue(),'')
  const search = async (query,outcome) => {
    await field.fill(query)
    const [response] = await Promise.all([
      page.waitForResponse(r=>r.url()===base+'/api/evidence/search' && r.request().method()==='POST'),
      page.getByRole('button',{name:'Search evidence',exact:true}).click(),
    ])
    assert.ok(response.ok())
    assert.equal(response.headers()['cache-control'],'no-store')
    assert.deepEqual(response.request().postDataJSON(),{query,mode:'question'})
    const answer=await response.json()
    assert.equal(answer.outcome,outcome)
    for(const key of ['comparison','claimLinks','encounter','answers','facts','history'])
      assert.ok(!Object.hasOwn(answer,key))
    assert.equal(answer.trace.populationFilter,false)
    assert.equal(await page.locator('.research-comparison').count(),0)
    return answer
  }
  const match = await search('Can hay fever cause sneezing?','passages')
  assert.equal(match.passages.length,1)
  assert.equal(match.passages[0].id,'hay-fever-symptoms')
  await page.locator('.evidence-results').getByText(/cannot establish a cause/).waitFor()
  await page.getByRole('button',{name:'Inspect citation',exact:true}).click()
  const citation = page.locator('.citation')
  await citation.waitFor()
  assert.ok((await citation.innerText()).includes(match.passages[0].text))
  const unavailable = await search('Can sneezing cause runny nose?','unavailable')
  assert.equal(unavailable.passages.length,0)
  await page.getByText('No supporting passage found',{exact:true}).waitFor()
  assert.equal(await citation.count(),0)
  assert.equal(await page.locator('.research-comparison').count(),0)
  console.log('PASS independent question, citation and abstention without visit details',phase)
}

// Supplemental engines use the actual controls at narrow width. Retain the
// original 22 Chromium checks, including PDF and network throttling, separately.
async function visit(page,api) {
  const button = name => page.getByRole('button',{name,exact:true})
  const section = name => page.getByRole('navigation',{name:'Encounter sections'})
    .getByRole('button',{name,exact:true}).click()
  const topic = () => page.getByRole('heading',{name:'Nasal allergies',exact:true}).waitFor()
  const download = async () => {
    stage='report'
    await section('Report')
    const saving = page.waitForEvent('download')
    await button('Save history with sources (v2)').click()
    const file = await saving
    try {
      const v = JSON.parse(await require('node:fs/promises').readFile(await file.path(),'utf8'))
      assert.equal(v.exportVersion,'clinical-history/2')
      assert.equal(v.originProfile,'clinical-history/origins-2')
      assert.equal(v.reviewStatus,'not_clinician_reviewed')
      assert.ok(v.demo && v.modelGuidance && v.previewNotice)
      assert.ok(v.sentenceOrigins.some(o => o.pointer==='/concern' && o.current))
      assert.equal(v.assessmentAcknowledgments.length,1)
      assert.equal(v.assessments[0].items.length,2)
      return v
    } finally { await file.delete() }
  }
  const correction = 'My nose was runny yesterday. Fictional offline example.'
  assert.equal(await page.evaluate(()=>window.innerWidth),360)
  let first
  if(phase==='source'){
    stage='configure'
    await button('Model settings').click()
    await page.getByRole('combobox',{name:'Provider',exact:true}).selectOption('demo')
    await button('Test connection').click()
    await page.getByRole('status').filter({hasText:/available|verified/}).waitFor()
    await button('Save provider').click()
    stage='intake'
    await button('New encounter').click()
    for(const name of ['Is the concern related to pregnancy?','Are you reporting a possible emergency right now?'])
      await page.getByRole('group',{name}).getByLabel('No',{exact:true}).check()
    await page.getByRole('checkbox').check()
    await button('Start interview').click()
    stage='answers'
    for(const answer of ['Yesterday','After being outdoors','I take no medicines or supplements.','Not sure','Not applicable','Skip this question']){
      await button(answer).click()
      await button('Save answer').click()
    }
    stage='confirm'
    await button('No, nothing new or worse').click()
    await button('Confirm my history').click()
    const limits=page.getByRole('checkbox',{name:/I understand these limits/})
    await limits.waitFor()
    assert.ok(!await limits.isChecked() && await button('Suggest topics').isDisabled())
    await limits.check()
    stage='topics'
    await button('Suggest topics').click()
    await topic()
    first=await download()
    stage='correct'
    await section('History review')
    await button('Correct finding: Runny nose').click()
    await page.getByLabel('Corrected wording').fill(correction)
    await button('Save correction').click()
    await page.getByText(/The earlier topics are outdated/).first().waitFor()
  } else {
    stage='reopen'
    // Several scripted visits share the same concern. Reopen the original
    // journal entry, even if restoring the database changed the sort order.
    const receipt=process.env.QA_VISIT_RECEIPT
    assert.match(receipt,/^[a-f0-9]{64}$/)
    const {encounters}=await api('/encounters')
    const index=encounters.findIndex(row=>digest(row.id)===receipt)
    assert.ok(index>=0)
    const row=page.locator('.journal-row').nth(index)
    await row.waitFor()
    assert.match(await row.innerText(),/My nose is runny and I keep sneezing/)
    // Check that the intended journal row can actually receive a pointer.
    // Allow late font loading to finish before positioning it. Do not force
    // clicks, dispatch events or bypass the browser's actionability checks.
    stage='position'
    await page.evaluate(()=>document.fonts.ready.then(()=>true))
    await row.evaluate(el=>el.scrollIntoView({block:'center',behavior:'instant'}))
    const ready = await page.waitForFunction(index=>{
      const el=document.querySelectorAll('.journal-row')[index]
      if(!el || el.disabled || document.hidden)return false
      const {x,y,width,height}=el.getBoundingClientRect()
      return width>0 && height>0 && el.contains(document.elementFromPoint(x+width/2,y+height/2))
    },index)
    await ready.dispose()
    // Exercise real pointer entry before clicking. The row must both match
    // the receipt and remain an unobstructed target after the hover.
    const box=await row.boundingBox()
    assert.ok(box && box.width>0 && box.height>0)
    await page.mouse.move(box.x+box.width/2,box.y+box.height/2,{steps:4})
    await page.waitForFunction(index=>document.querySelectorAll('.journal-row')[index]?.matches(':hover'),index)
    stage='click'
    try {
      await row.click()
    } catch (err) {
      const detail=String(err.message)
      const category=detail.includes('intercepts pointer events')?'obscured':
        detail.includes('not stable')?'moving':detail.includes('not enabled')?'disabled':
        detail.includes('outside of the viewport')?'outside':detail.includes('not visible')?'hidden':'unknown'
      const markers=['waiting for locator','locator resolved to','attempting click action','waiting for element',
        'enabled and stable','scrolling into view','done scrolling','performing click action','click action done',
        'scheduled navigations','retrying click action','detached']
      console.error('VISIT_ACTION',category,markers.map(s=>Number(detail.includes(s))).join(''))
      throw err
    }
    await section('History review')
  }
  stage='history'
  await page.locator('.screen-encounter blockquote').filter({hasText:correction}).first().waitFor()
  const changed=await download()
  stage='verify'
  assert.ok(changed.historyRevision>changed.assessments[0].historyRevision)
  assert.equal(changed.currentAssessmentVersion||0,0)
  assert.ok(changed.outdatedAssessmentVersions.includes(changed.assessments[0].version))
  if(first){
    assert.equal(changed.id,first.id)
    assert.deepEqual(changed.assessments,first.assessments)
    console.log('VISIT_RECEIPT',digest(first.id))
  } else {
    assert.equal(digest(changed.id),process.env.QA_VISIT_RECEIPT)
  }
  assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+1))
  console.log('PASS',phase,'360px scripted history, correction retained, original topics outdated, v2 download and origins')
}
