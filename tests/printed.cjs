// Synthetic printed rows only. No file input, model endpoint or body images.
// The runner provides a new, network-isolated database for these 30 uploads.
const assert = require('node:assert/strict')
const engine = process.env.QA_RECORD_BROWSER || 'chromium'
assert.ok(['chromium', 'firefox', 'webkit'].includes(engine))
const driver = engine === 'chromium' ? require('playwright') : require('/qa-engines/node_modules/playwright')
const {randomBytes,createHash} = require('node:crypto')
const requestId = () => randomBytes(16).toString('hex')
const base = 'http://127.0.0.1:8080'
let stage='startup', panel=0, status=0
;(async()=>{
  assert.equal(process.env.CLINICAL_E2E_URL,base)
  const browser = await driver[engine].launch(engine === 'chromium'
    ? {executablePath:process.env.PLAYWRIGHT_CHROMIUM_EXECUTABLE_PATH} : {})
  if (process.env.QA_RECORD_BROWSER) console.log('Record browser',engine,browser.version())
  try {
    const page=await browser.newPage({viewport:{width:360,height:760}})
    page.setDefaultTimeout(15000)
    let external=0
    page.on('request', r => {
      const u=new URL(r.url())
      if (u.protocol.startsWith('http') && u.origin!==base) external++
    })
    let csrf=''
    const api=async(path,method,options={})=>{
      const res=await page.request.fetch(base+'/api'+path,{...options,method,
        headers:{Origin:base,'X-CSRF-Token':csrf}})
      status=res.status()
      assert.ok(res.ok(),path.split('/')[1]+' returned '+res.status())
      assert.equal(res.headers()['cache-control'],'no-store')
      const obj=await res.json()
      if(obj.csrf)csrf=obj.csrf
      return obj
    }
    stage='setup'
    assert.ok((await api('/session','GET')).setupRequired)
    const state=await api('/setup','POST',{data:{username:'synthetic-owner',password:process.env.CLINICAL_E2E_PASSWORD}})
    const provider={kind:'demo',model:'synthetic',endpoint:'',structured:'auto'}
    await api('/settings','PUT',{data:{provider}})
    let e=await api('/encounters','POST',{data:{requestId:requestId(),reportFirst:true,age:35,
      pregnancyRelated:false,urgentNow:false,concern:'It burns when I urinate.',noticeVersion:state.noticeVersion,disclosedProvider:provider}})
    const images=new Set()
    const discrepancies=[]
    let checkedViewer=false
    for(let i=0;i<30;i++) {
      panel=i+1
      stage='render'
      const value=(12+i/10).toFixed(1)
      const unit=i%3===0?'':'mg/L'
      const label=['Sample A','Sample B','Sample C'][Math.floor(i/10)]
      const line=(label+': '+value+' '+unit).trim()
      const y=170+20*(i%4)
      const x=40+(i%5)*14
      const encoded=await page.evaluate(({line,x,y,i})=>{
        const canvas=document.createElement('canvas')
        canvas.width=1100
        canvas.height=300
        const ctx=canvas.getContext('2d')
        ctx.fillStyle='#fff'
        ctx.fillRect(0,0,1100,300)
        ctx.fillStyle='#151515'
        ctx.font='36px sans-serif'
        ctx.fillText('Fictional test panel',40,65)
        ctx.font=(44+(i%3)*4)+'px sans-serif'
        ctx.fillText(line,x,y)
        return canvas.toDataURL('image/png').split(',')[1]
      },{line,x,y,i})
      const buffer=Buffer.from(encoded,'base64')
      const sha=createHash('sha256').update(buffer).digest('hex')
      images.add(sha)
      const file={name:'fictional-'+(i+1)+'.png',mimeType:'image/png',buffer}
      stage='upload'
      e=await api('/encounters/'+e.id+'/documents','POST',{multipart:{file,requestId:requestId(),revision:String(e.revision),belongsTo:'self',purpose:'Printed fixture',priority:'Review'}})
      stage='extraction'
      assert.equal(e.documents.length,i+1)
      assert.equal(e.facts?.length||0,0)
      assert.equal(e.reportReviews?.length||0,0)
      assert.ok(!e.pending)
      const rows=e.documents.at(-1).rows
      assert.ok(rows.length && rows.every(r=>r.uncertain))
      const r=rows.find(r=>r.original===line)
      const b=r?.region
      const bounds=b && b.pageWidth===1100 && b.pageHeight===300 && Math.abs(b.x-x)<10 &&
        b.y>=y-55 && b.y<y-18 && b.y+b.height>=y-5 && b.y+b.height<y+15 && b.width>165
      if(!r||r.name!==label||r.value!==value||r.units!==unit||!bounds) {
        discrepancies.push(i+1)
        console.error('CHECK',i+1,sha,line,JSON.stringify(rows.map(({original,name,value,units,region})=>({original,name,value,units,region}))))
      } else if(!checkedViewer) {
        stage='viewer'
        await page.goto(base)
        await page.locator('.journal-row').first().click()
        await page.getByRole('navigation',{name:'Encounter sections'}).getByRole('button',{name:'Source reports',exact:true}).click()
        const card=page.locator('.passage-card').filter({hasText:line}).first()
        await card.getByRole('button',{name:'View original page'}).click()
        await card.getByText(/approximate line read/).waitFor()
        const mark=card.locator('svg.ocr-outline rect').last()
        await mark.waitFor({state:'visible'})
        stage='geometry'
        const scaled=async()=>{
          await card.locator('.page-raster img').evaluate(el=>el.decode())
          const img=await card.locator('.page-raster img').boundingBox()
          const box=await mark.boundingBox()
          assert.ok(box && img && img.height>0)
          const sx=img.width/b.pageWidth, sy=img.height/b.pageHeight
          const pad=Math.ceil(b.pageWidth/60)
          // Chromium's bounding box includes one half of the 2px stroke on each edge.
          assert.equal(await mark.getAttribute('stroke-width'),'2')
          assert.ok(Math.abs(img.x+sx*(b.x-pad)-1-box.x)<0.2 && Math.abs(img.y+sy*(b.y-pad)-1-box.y)<0.2)
          assert.ok(Math.abs(sx*(b.width+2*pad)+2-box.width)<0.2 && Math.abs(sy*(b.height+2*pad)+2-box.height)<0.2)
          assert.ok(box.y+2<img.y+b.y*sy && box.y+box.height-2>img.y+(b.y+b.height)*sy, 'outline touches digits')
        }
        await scaled()
        if (process.env.QA_SCREEN==='printed') {
          const screenshot=await card.screenshot({animations:'disabled'})
          console.log('SYNTHETIC_SCREEN '+screenshot.toString('base64'))
        }
        await card.getByRole('button',{name:'Enlarge page'}).click()
        await scaled()
        checkedViewer=true
      }
    }
    stage='summary'
    assert.equal(images.size,30)
    assert.equal(external,0)
    assert.equal((await api('/encounters/'+e.id+'/usage','GET')).calls,0)
    console.log('Printed panels · 30 unique ·',30-discrepancies.length,'exact text, values, units and regions · zero auto-accepted · zero model calls')
    assert.ok(checkedViewer)
    assert.deepEqual(discrepancies,[])
  } finally {await browser.close()}
})().catch(e=>{
  const reason=['AssertionError','TimeoutError','TypeError'].includes(e.name) ? e.name : 'Error'
  const source=e.stack?.match(/\[stdin\]:(\d{1,4}):/)?.[1] || '0'
  console.error('PANEL_FAILURE',stage,panel,status,reason,source)
  console.error(e.stack)
  process.exitCode=1
})
