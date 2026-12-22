import {useState} from 'react'
import {api} from './api'

type Preview = { text:string; count:number; version:string }

export function Disclosure({text}: {text:string}){
  const [result,setResult] = useState<{input:string; data:Preview}>()
  const [busy,setBusy] = useState(false)
  const [error,setError] = useState(false)
  async function preview() {
    setError(false)
    setBusy(true)
    setResult(undefined)
    try {
      setResult({input:text,data:await api<Preview>('/disclosure/preview','POST',{text})})
    } catch {
      setError(true)
    } finally {
      setBusy(false)
    }
  }
  return <section className="disclosure" aria-label="Text privacy">
    <p>The installation masks recognized identifiers before a model request. Names, dates or other details may still identify you. Remove unnecessary details yourself.</p>
    <button type="button" className="secondary" disabled={busy||!text.trim()} onClick={()=>void preview()}>
      {busy?'Checking locally…':'Preview masked text'}
    </button>
    <p className="status">This checks the text above on your server. It sends nothing to a model. Age, selected records and later answers may also be used during the interview. Audio has separate permissions.</p>
    {error && <p role="alert">The privacy preview is unavailable. Review your text and retry before continuing.</p>}
    {result && result.input===text && <div role="status">
      <strong>{result.data.count} replacements · {result.data.version}</strong>
      <p className="disclosure-text">{result.data.text}</p>
    </div>}
  </section>
}
