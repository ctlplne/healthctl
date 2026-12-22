import {it,expect} from 'vitest'
import {groupedRows} from './comparison'
function report(id:string,units:string,flag:string,collectionDate:string,demo=false,name='Fictional'){
  return {source:id,id,demo,row:{name,id,units,flag,collectionDate,issueDate:'',original:'',locator:'page 1',referenceRange:'2–3',value:'<3',uncertain:false,subject:'self',note:''}}
}
it('separates labels, missing units, demos and rejects uncertain rows while preserving printed values',()=>{
  const a=report('a','mg','H','2025-02-02'),b=report('b','mg','','2026-02-02')
  const items=[a,b,report('c','g','',''),report('d','mg','','',true),report('e','mg','','',false,'Fict'),report('f','','',''),report('g','','','')]
  const groups=groupedRows(items,true)
  expect(groups.length).toBe(6)
  expect(groups[0]).toEqual([a,b])
  expect(groupedRows(items,false)[0]).toEqual([b,a])
  a.row.uncertain=true
  expect(groupedRows([a],true)).toHaveLength(0)
})

it('uses explicit aliases only within matching units, code and workspace',()=>{
  const a=report('a','u','H','2026-01-01',false,'Fictional Violet')
  const b=report('b','u','','2026-01-02',false,'FV')
  const aliases={FV:'Fictional Violet'}
  expect(groupedRows([a,b],true,null)).toHaveLength(2)
  expect(groupedRows([a,b],true,aliases)).toEqual([[a,b]])
  expect(groupedRows([a,{...b,code:'Other'}],true,aliases)).toHaveLength(2)
  expect(groupedRows([a,{...b,demo:true}],true,aliases)).toHaveLength(2)
  b.row.units='mm'
  expect(groupedRows([a,b],true,aliases)).toHaveLength(2)
})
