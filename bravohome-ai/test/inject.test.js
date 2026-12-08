'use strict'
// Comprobaciones estáticas de inject.js: se ejecuta en el origen de la SPA,
// así que no puede abrir vías de XSS ni saltarse la CSP.
const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const path = require('node:path')
const vm = require('node:vm')

const src = fs.readFileSync(path.join(__dirname, '..', 'inject.js'), 'utf8')

test('inject.js es JavaScript válido', () => {
  assert.doesNotThrow(() => new vm.Script(src, { filename: 'inject.js' }))
})

test('inject.js no usa sumideros de HTML ni evaluación dinámica', () => {
  for (const sink of ['innerHTML', 'outerHTML', 'insertAdjacentHTML', 'document.write', 'eval(', 'new Function', 'setAttribute(\'on', '.style.']) {
    assert.ok(!src.includes(sink), sink)
  }
})

test('inject.js solo habla con su propio origen', () => {
  for (const url of src.match(/fetch\(\s*[^)]*/g) ?? []) assert.doesNotMatch(url, /https?:\/\//)
  assert.match(src, /credentials: 'same-origin'/)
})

test('inject.js abre las fuentes sin opener ni referer y solo si son http(s)', () => {
  assert.match(src, /rel = 'noopener noreferrer'/)
  assert.match(src, /\^https\?:\\\/\\\/\/i\.test\(s\.uri\)/)
})

test('inject.js rechaza fotos SVG', () => {
  assert.match(src, /\/svg\/i\.test\(m\[1\]\)/)
})

test('inject.js se engancha al modal de creación por #photo-uploader y h2', () => {
  assert.match(src, /querySelector\('#photo-uploader'\) && d\.querySelector\('h2'\)/)
  assert.match(src, /new MutationObserver/)
})
