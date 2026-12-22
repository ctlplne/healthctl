import assert from 'node:assert/strict'
import { wording } from './wording.mjs'

// These fixtures ensure the check sees all rendering forms and doesn't
// rewrite original record fields or alter the protocol.
const check = (source, count) => assert.equal(wording('clinic.tsx', source).length, count, source)
check("const active = user.role === 'patient'", 0)
check("load('/clinic/patients?q=' + search)", 0)
check("const view = <p>{record.patient.quote}</p>", 0)
check("const view = <p>Patient’s age</p>", 1)
check("const view = <button aria-label='Patient' />", 1)
check("const view = <button aria-label={'patient'} />", 1)
check("const text = 'For patients'", 1)
check('const text = `View ${count} patients`', 1)
check("const view = <p>Outpatient clinic</p>", 0)
