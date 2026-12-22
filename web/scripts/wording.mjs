// Use the parser already locked with Vite. Inspect authored labels and
// strings, never runtime source quotations or internal variable names.
import { parseSync } from 'rolldown/utils'

export function wording(name, source) {
  const {program,errors} = parseSync(name,source)
  const problems = errors.map(e => name + ': ' + e.message)
  function inspect(node,parent) {
    if (!node || typeof node !== 'object') return
    const text = node.type === 'TemplateElement' ? node.value.cooked :
      ['JSXText', 'Literal'].includes(node.type) ? node.value : undefined
    if (typeof text === 'string' && /\bpatients?\b/i.test(text)) {
      const literal = node.type === 'Literal' && parent.type !== 'JSXAttribute'
      const allowed = literal && (
        ((name === 'clinic.tsx' || name === 'types.ts' || name === 'main.tsx') && text === 'patient'
          && ['BinaryExpression', 'TSLiteralType'].includes(parent.type)) ||
        (name === 'clinic.tsx' && ['/clinic/patients', '/clinic/patients/', '/clinic/patients?q='].includes(text)) ||
        (name === 'region.ts' && ['patient height', 'patient weight'].includes(text))
      )
      if (!allowed) problems.push(name + ':' + source.slice(0,node.start).split('\n').length + ': describe the person or role in product wording')
    }
    for(const value of Object.values(node)) {
      if(Array.isArray(value)) for(const child of value) inspect(child,node)
      else if(value?.type) inspect(value,node)
    }
  }
  inspect(program,null)
  return problems
}
