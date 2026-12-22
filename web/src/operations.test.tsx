import { afterEach, expect, it } from 'vitest'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { CheckList, CurrentDemand, pricingText } from './operations'

afterEach(cleanup)

it('distinguishes an estimate of zero from missing prices and an empty period', () => {
  expect(pricingText()).toMatch(/unavailable/)
  const priced = { state:'estimated' as const, operations:1, priced:1, incomplete:0, subtotalUSD:0 }
  expect(pricingText(priced)).toContain('Estimated usage USD 0.0000')
  expect(pricingText({...priced,state:'empty',operations:0,priced:0,subtotalUSD:null})).toMatch(/No model operations/)
  expect(pricingText({...priced,state:'unavailable',priced:0,incomplete:1,subtotalUSD:null})).not.toContain('USD')
  expect(pricingText({...priced,state:'partial',operations:3,incomplete:2,subtotalUSD:0.5})).toContain('Subtotal USD 0.5000')
  expect(pricingText({...priced,state:'partial',operations:3,incomplete:2,subtotalUSD:0.5})).toContain('Total unavailable')
  expect(pricingText({...priced,subtotalUSD:null})).not.toContain('USD')
})

const row = {area:'Deployment',state:'blocked',scope:'Care',owner:'Deployment owner',evidence:'No authorization',action:'Review sign-offs.'}
const rows = [row,{...row,area:'Storage',owner:'Operator',state:'observed',action:'Restore the latest copy.'},
  {...row,area:'Integrations',owner:'Operator',state:'optional',action:'Exercise the connector.'}]
it('keeps the decision visible, separates optional checks and clears empty filters', () => {
  render(<CheckList checks={rows} checkedAt="2026-01-01T00:00:00Z" />)
  const who = screen.getByLabelText('Responsible role')
  const query = screen.getByLabelText('Find a check')
  fireEvent.change(who,{target:{value:'Operator'}})
  expect(screen.queryByText('Deployment · blocked')).toBeNull()
  expect(screen.getByText(/Real-world deployment remains blocked/)).toBeTruthy()
  expect(screen.getByText('Integrations · optional')).toBeTruthy()
  fireEvent.change(query,{target:{value:'  RESTORE  '}})
  expect(screen.getByText('Storage · observed')).toBeTruthy()
  expect(screen.queryByText('Integrations · optional')).toBeNull()
  fireEvent.change(query,{target:{value:'review'}})
  expect(screen.getByText(/No checks match/)).toBeTruthy()
  fireEvent.click(screen.getByRole('button',{name:'Clear filters'}))
  expect(screen.getByText('Deployment · blocked')).toBeTruthy()
  expect(screen.getByText('Integrations · optional')).toBeTruthy()
})

it('distinguishes missing counters, local saturation, expired work and unreliable clock readings', () => {
  const base = {queued:3, running:7, oldestSeconds:120, databaseInUse:2, databaseLimit:12}
  const { rerender } = render(<CurrentDemand snapshot={base}/>)
  expect(screen.getByText(/unavailable/)).toBeTruthy()
  const full = {...base,workers:{busy:2,capacity:2},expiredJobs:0,unleasedJobs:0,unknownOutcomes:0,futureJobs:0}
  rerender(<CurrentDemand snapshot={full}/>)
  expect(screen.getByText(/2 of 2 background/)).toBeTruthy()
  expect(screen.getByText(/oldest wait 120s/)).toBeTruthy()
  expect(screen.getByText(/Work is waiting/)).toBeTruthy()
  rerender(<CurrentDemand snapshot={{...full,expiredJobs:1,unknownOutcomes:3,futureJobs:1}}/>)
  expect(screen.getByRole('status').textContent).toContain('usage before retrying')
  expect(screen.getByRole('status').textContent).toContain('3 lost claims')
  expect(screen.getByText(/database clock/)).toBeTruthy()
  expect(screen.queryByText(/oldest wait/)).toBeNull()
  rerender(<CurrentDemand snapshot={{...full,workers:{busy:0,capacity:0}}}/>)
  expect(screen.getByText(/No background workers/)).toBeTruthy()
})
