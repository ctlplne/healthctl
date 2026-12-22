import {useEffect, useState} from 'react'
import {api} from './api'

type Profile = {id:number; label:string; carer:string; relationship:string; authorizedAt:string}

export function Household({scope,run,busy,manage}:{
  scope:number; run:(job:()=>Promise<void>)=>void;busy:boolean;manage:boolean
}){
  const [profiles,setProfiles]=useState<Profile[]>([])
  const [target,setTarget]=useState(0)
  const [confirmation,setConfirmation]=useState('')
  const [label,setLabel]=useState('')
  const [carer,setCarer]=useState('')
  const [relationship,setRelationship]=useState('')
  const [authorized,setAuthorized]=useState(false)
  const [error,setError]=useState(false)
  const [expanded,setExpanded]=useState(false)
  const list=async()=> (await api<{profiles:Profile[]}>('/profiles')).profiles
  useEffect(()=>{
    if(scope<3 && !expanded)return
    let current=true
    setError(false)
    list().then(p=>{if(current)setProfiles(p)}).catch(()=>{if(current)setError(true)})
    return ()=>{current=false}
  },[expanded,scope])
  const change=(id:number)=>run(async()=>{
    await api('/profiles/switch','POST',{id})
    location.replace('/')
  })
  if(scope>=3){
    const p=profiles.find(p=>p.id===scope)
    return <section className="panel profile-banner" aria-label="Current household profile">
      <strong>{p ? 'Recording for '+p.label : 'Household profile'}</strong>
      {p && <p>Reported by {p.carer} ({p.relationship}). The installation owner manages this journal.</p>}
      {error && <p role="alert">Profile details unavailable. Return to your journal and reopen the profile.</p>}
      <button className="secondary" disabled={busy} onClick={()=>change(1)}>Return to my journal</button>
    </section>
  }
  if(!manage)return null
  return <details className="panel" onToggle={e=>setExpanded(e.currentTarget.open)}>
    <summary>Household profiles</summary>
    <p>Keep one history per person. Use a fictional adult for this preview. Switching profiles ends this session in other tabs. Save any edits first.</p>
    {error && <p role="alert">Could not load profiles. Close this section and reopen it to try again.</p>}
    {profiles.map(p=><section key={p.id} className="profile-row">
      <h3>{p.label}</h3>
      <p>{p.carer} · {p.relationship}</p>
      <div className="actions">
        <button className="secondary" disabled={busy} onClick={()=>change(p.id)}>Open profile for {p.label}</button>
        <button className="text-button" disabled={busy} onClick={()=>{setTarget(p.id);setConfirmation('')}}>Remove profile for {p.label}</button>
      </div>
      {target===p.id && <div>
        <p>Erase this profile’s journal, diary, files, access links and sessions. Prior downloads, backups and data sent to other services may remain.</p>
        <label>Type DELETE for {p.label}<input autoComplete="off" value={confirmation} onChange={e=>setConfirmation(e.target.value)}/></label>
        <button className="danger-button" disabled={busy||confirmation!=='DELETE'} onClick={()=>run(async()=>{
          await api('/profiles/'+p.id,'DELETE',{confirm:confirmation})
          setProfiles(await list())
          setTarget(0)
          setConfirmation('')
        })}>Erase profile and records</button>
        <button className="secondary" onClick={()=>setTarget(0)}>Cancel removal</button>
      </div>}
    </section>)}
    <form onSubmit={e=>{
      e.preventDefault()
      run(async()=>{
        await api('/profiles','POST',{label,carer,relationship,authorized})
        setLabel('');setCarer('');setRelationship('');setAuthorized(false)
        setProfiles(await list())
      })
    }}>
      <h3>Add an adult profile</h3>
      <label>Profile name<input required autoComplete="off" maxLength={80} value={label} onChange={e=>setLabel(e.target.value)}/></label>
      <label>Your name as carer<input required autoComplete="off" maxLength={48} value={carer} onChange={e=>setCarer(e.target.value)}/></label>
      <label>Your relationship<input required autoComplete="off" maxLength={29} value={relationship} onChange={e=>setRelationship(e.target.value)}/></label>
      <p>Each profile has its own provider choice. Your linked accounts remain yours. Your name and relationship appear with your answers and exports.</p>
      <label className="check"><input type="checkbox" required checked={authorized} onChange={e=>setAuthorized(e.target.checked)}/>I have permission to manage this person’s health history.</label>
      <button className="primary" disabled={busy||!authorized}>Add household profile</button>
    </form>
  </details>
}
