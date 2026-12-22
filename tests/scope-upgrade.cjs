// Only from verify_disconnected.py and only against disposable loopback data.
// Pass a synthetic record ID and a comparison digest between test processes.
// Never print credentials, headers, clinical content or provider responses.
const assert = require('node:assert/strict')
const {createHash,randomBytes}=require('node:crypto')
const {request}=require('playwright')
const base='http://127.0.0.1:8080'
let stage='start'
;(async()=>{
  assert.equal(process.env.CLINICAL_E2E_URL,base)
  const mode=process.env.STEP
  assert.ok(['seed','restricted','rollback'].includes(mode))
  const ctx=await request.newContext()
  try {
    let csrf=''
    const api=async(path,data,method=data?'POST':'GET')=>{
      const res=await ctx.fetch(base+'/api'+path,{data,method,maxRedirects:0,
        headers:{Origin:base,'X-CSRF-Token':csrf}})
      if (!res.ok()) throw new Error(String(res.status()))
      assert.equal(res.headers()['cache-control'],'no-store')
      const obj=await res.json()
      if(obj.csrf)csrf=obj.csrf
      return obj
    }
    stage='login'
    const state=await api('/login',{username:'synthetic-owner',password:process.env.CLINICAL_E2E_PASSWORD})
    assert.ok(!state.restoreReview)
    const receipt=()=>randomBytes(16).toString('hex')
    const proof=[]
    if(mode==='seed'){
      stage='settings'
      const provider={kind:'demo',model:'synthetic',endpoint:'',structured:'auto'}
      await api('/settings',{provider},'PUT')
      const notices=await api('/session')
      for (const [age,pregnancyRelated,urgentNow] of [[29,true,false],[12,false,true],[17,true,true]]){
        stage='intake-'+age
        let e=await api('/encounters',{age,pregnancyRelated,urgentNow,concern:'My nose is runny and I keep sneezing.',
          requestId:receipt(),noticeVersion:notices.noticeVersion,disclosedProvider:provider})
        assert.ok(e.demo && !e.scopeReason && e.scope.children && e.scope.pregnancy)
        if(!urgentNow){
          for(const [action,text] of [['answer','Yesterday'],['answer','After being outdoors'],['review',''],['confirm',''],['assess','']]){
            stage='earlier-'+action
            const confirm=action==='assess'?{assessmentAcknowledged:true,assessmentNoticeVersion:notices.assessmentNotice.version}:{}
            e=await api('/encounters/'+e.id+'/actions',{action,text,requestId:receipt(),revision:e.revision,...confirm})
          }
          assert.ok(e.assessments.at(-1).items.length)
        }else assert.ok(e.warnings.some(w=>w.active))
        proof.push({id:e.id})
      }
    }else proof.push(...JSON.parse(process.env.QA_SCOPE_RECEIPT))
    assert.equal(new Set(proof.map(x=>x.id)).size,3)
    for (const [i,item] of proof.entries()){
      stage='export-'+i
      const path='/encounters/'+item.id
      const r=await api(path+'/export')
      assert.ok(r.demo && r.scope.children && r.scope.pregnancy)
      assert.equal(r.age,[29,12,17][i])
      assert.equal(r.pregnancyRelated,i!==1)
      if(i)assert.ok(r.warnings.some(w=>w.active))
      else assert.ok(r.assessments.at(-1).items.length)
      stage='retention-'+i
      const fields=['id','age','pregnancyRelated','revision','historyRevision','confirmedRevision','intakeHistory',
        'scope','answers','facts','warnings','summaries','assessments','assessmentAcknowledgments']
      const digest=createHash('sha256').update(JSON.stringify(fields.map(k=>r[k]))).digest('hex')
      if(mode==='seed') item.digest=digest
      else assert.equal(digest,item.digest)
      stage='visibility-'+i
      const b=await api(path+'/brief')
      if(mode==='restricted'){
        assert.equal(r.state,'unsupported_scope')
        assert.ok(r.scopeReason && b.scopeReason && !r.pending && !r.question)
        assert.ok(!r.currentAssessmentVersion && !b.assessment && !b.assessmentVersion)
        if(i)assert.ok(b.warnings.some(w=>w.active))
        else assert.deepEqual(r.outdatedAssessmentVersions,[r.assessments.at(-1).version])
      }else{
        assert.ok(!r.scopeReason)
        if(!i)assert.ok(r.currentAssessmentVersion && b.assessment?.items.length)
      }
    }
    process.stdout.write(JSON.stringify(proof))
  }finally{await ctx.dispose()}
})().catch(e=>{
  console.error('Specialist history failure',stage,/^\d{3}$/.test(e.message)?e.message:'check failed')
  process.exitCode=1
})
