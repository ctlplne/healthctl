import { describe, expect, it } from 'vitest'
import { ticked, toggleTick } from './ticks'

const choices = ['Cough', 'Chest pain', 'Palpitations', 'None of these']

describe('tick-box answers', () => {
  it('adds and removes ticks in the listed order', () => {
    let a = toggleTick('', 'Palpitations', choices)
    a = toggleTick(a, 'Cough', choices)
    expect(a).toBe('Cough, Palpitations')
    expect(toggleTick(a, 'Cough', choices)).toBe('Palpitations')
    expect(ticked(a, choices)).toEqual(['Cough', 'Palpitations'])
  })
  it('makes "none of these" exclusive', () => {
    expect(toggleTick('Cough, Chest pain', 'None of these', choices)).toBe('None of these')
    expect(toggleTick('None of these', 'Cough', choices)).toBe('Cough')
    expect(toggleTick('None of these', 'None of these', choices)).toBe('')
  })
  it('treats the user’s own words as no ticks', () => {
    expect(ticked('My hands shake', choices)).toEqual([])
    expect(toggleTick('My hands shake', 'Cough', choices)).toBe('Cough')
  })
})
