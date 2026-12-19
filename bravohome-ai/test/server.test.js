'use strict'
// Pila completa: navegador -> sidecar -> BravoHome falso / Gemini falso.
const test = require('node:test')
const assert = require('node:assert/strict')
const http = require('node:http')
const net = require('node:net')
const { createSidecar } = require('../server.js')
const { listen, close, pngBytes, fakeBravoHome, VALID_COOKIE } = require('./helpers.js')

const quiet = () => {}

async function setup(t, { key = 'test-key', gemini, rateMax, trustProxy = false } = {}) {
  const bh = fakeBravoHome()
  const bhUrl = await listen(bh.server)

  const geminiCalls = []
  const assets = http.createServer((req, res) => {
    if (req.url === '/page') {
      res.writeHead(200, { 'content-type': 'text/html' })
      return res.end('<html><head><meta property="og:image" content="/photo.png"></head></html>')
    }
    if (req.url === '/photo.png') {
      res.writeHead(200, { 'content-type': 'image/png' })
      return res.end(pngBytes(6 * 1024))
    }
    if (req.url === '/broken.jpg') {
      res.writeHead(404)
      return res.end()
    }
    let body = ''
    req.on('data', (c) => { body += c })
    req.on('end', () => {
      geminiCalls.push({ url: req.url, headers: req.headers, body: JSON.parse(body) })
      if (gemini) return gemini(req, res, assetsUrl)
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify({
        candidates: [{
          content: {
            parts: [{
              text: JSON.stringify({
                name: 'Bosch GSR 12V-15',
                description: 'Taladro atornillador compacto.',
                manufacturer: 'Bosch',
                modelNumber: '0601868109',
                tags: ['Herramientas', 'Taladro', 'Bosch'],
                price: { amount: 89.9, currency: 'EUR', store: 'Amazon', url: `${assetsUrl}/page` },
                imageUrls: [`${assetsUrl}/broken.jpg`],
                productPageUrls: [],
              }),
            }],
          },
          groundingMetadata: { groundingChunks: [{ web: { uri: `${assetsUrl}/page`, title: 'Amazon' } }] },
        }],
      }))
    })
  })
  const assetsUrl = await listen(assets)

  const cfg = {
    port: 0, bravohomeUrl: bhUrl, geminiApiKey: key, geminiModel: 'gemini-test',
    country: 'Spain', currency: 'EUR', preferredShop: 'amazon.es', trustProxy,
  }
  // policy: () => false permite descargar las imágenes del servidor local de test.
  const sidecar = createSidecar(cfg, { log: quiet, geminiBaseUrl: assetsUrl, policy: () => false, rateMax })
  const url = await listen(sidecar)
  t.after(async () => {
    await close(sidecar)
    await close(bh.server)
    await close(assets)
  })
  return { url, bh, geminiCalls, host: new URL(url).host }
}

function fill(url, body, headers = {}) {
  return fetch(`${url}/__ai/fill`, {
    method: 'POST',
    headers: { 'content-type': 'application/json', cookie: VALID_COOKIE, ...headers },
    body: typeof body === 'string' ? body : JSON.stringify(body),
  })
}

test('proxy: inyecta el script en HTML y recalcula content-length', async (t) => {
  const { url, bh, host } = await setup(t)
  const res = await fetch(`${url}/home`, { headers: { 'accept-encoding': 'gzip, br' } })
  const text = await res.text()
  assert.equal(res.status, 200)
  assert.match(text, /<title>BravoHome<\/title><script src="\/__ai\/inject.js" defer><\/script><\/HEAD>/)
  assert.ok(text.includes('ñ'))
  assert.equal(Number(res.headers.get('content-length')), Buffer.byteLength(text))
  assert.equal(res.headers.get('etag'), null)
  assert.equal(res.headers.get('content-security-policy'), "script-src 'self'")
  const upstream = bh.seen.find(r => r.url === '/home')
  assert.equal(upstream.headers['accept-encoding'], undefined)
  assert.equal(upstream.headers['x-forwarded-host'], host)
  assert.equal(upstream.headers['x-forwarded-proto'], 'http')
  assert.equal(upstream.headers['x-forwarded-for'], '127.0.0.1')
})

test('proxy: JSON y cuerpos se transmiten sin modificar', async (t) => {
  const { url } = await setup(t)
  const res = await fetch(`${url}/api/v1/entities?q=a`, { method: 'POST', body: 'hello', headers: { 'content-type': 'text/plain' } })
  assert.equal(res.status, 200)
  assert.equal(res.headers.get('etag'), '"j1"')
  assert.deepEqual(await res.json(), { path: '/api/v1/entities?q=a', method: 'POST', body: 'hello' })
})

test('proxy: HTML comprimido se transmite tal cual (no se inyecta)', async (t) => {
  const { url } = await setup(t)
  const res = await fetch(`${url}/gzip.html`)
  assert.equal(res.status, 200)
  assert.equal(await res.text(), '<html><head></head><body>gz</body></html>')
})

test('proxy: el cliente no puede falsificar X-Forwarded-*', async (t) => {
  const { url, bh, host } = await setup(t)
  await fetch(`${url}/api/v1/status`, { headers: { 'x-forwarded-host': 'evil.test', 'x-forwarded-proto': 'https', 'x-real-ip': '1.2.3.4' } })
  const h = bh.seen.find(r => r.url === '/api/v1/status').headers
  assert.equal(h['x-forwarded-host'], host)
  assert.equal(h['x-forwarded-proto'], 'http')
  assert.equal(h['x-real-ip'], undefined)
})

test('proxy: con TRUST_PROXY toma IP y esquema del proxy inverso de confianza', async (t) => {
  // Arrange: DSM añade la IP real al final de X-Forwarded-For y fija el esquema.
  const { url, bh, host } = await setup(t, { trustProxy: true })
  // Act
  await fetch(`${url}/api/v1/status`, { headers: { 'x-forwarded-for': '6.6.6.6, 203.0.113.7', 'x-forwarded-proto': 'https', 'x-forwarded-host': 'evil.test' } })
  // Assert
  const h = bh.seen.find(r => r.url === '/api/v1/status').headers
  assert.equal(h['x-forwarded-for'], '203.0.113.7')
  assert.equal(h['x-forwarded-proto'], 'https')
  assert.equal(h['x-forwarded-host'], host)
})

test('proxy: con TRUST_PROXY y sin cabeceras usa el socket', async (t) => {
  const { url, bh } = await setup(t, { trustProxy: true })
  await fetch(`${url}/api/v1/status`, { headers: { 'x-forwarded-for': 'no-es-ip' } })
  const h = bh.seen.find(r => r.url === '/api/v1/status').headers
  assert.equal(h['x-forwarded-for'], '127.0.0.1')
  assert.equal(h['x-forwarded-proto'], 'http')
})

test('/__ai/fill: con TRUST_PROXY el rate limit es por IP real', async (t) => {
  const { url } = await setup(t, { rateMax: 1, trustProxy: true })
  assert.equal((await fill(url, { prompt: 'x' }, { 'x-forwarded-for': '203.0.113.1' })).status, 200)
  assert.equal((await fill(url, { prompt: 'x' }, { 'x-forwarded-for': '203.0.113.2' })).status, 200)
  assert.equal((await fill(url, { prompt: 'x' }, { 'x-forwarded-for': '203.0.113.1' })).status, 429)
})

test('proxy: upstream caído responde 502 JSON', async (t) => {
  const sidecar = createSidecar({ port: 0, bravohomeUrl: 'http://127.0.0.1:1', geminiApiKey: '', geminiModel: 'm', country: 'Spain', currency: 'EUR', preferredShop: 'x' }, { log: quiet })
  const url = await listen(sidecar)
  t.after(() => close(sidecar))
  const res = await fetch(`${url}/`)
  assert.equal(res.status, 502)
  assert.deepEqual(await res.json(), { error: 'bad gateway' })
})

test('proxy: puentea WebSocket (upgrade) en ambos sentidos', async (t) => {
  const { url, bh } = await setup(t)
  const { port } = new URL(url)
  const sock = net.connect(Number(port), '127.0.0.1')
  t.after(() => sock.destroy())
  // Sec-WebSocket-Key: nonce de ejemplo del RFC 6455, no es un secreto.
  sock.write('GET /api/v1/ws/events?tenant=g1 HTTP/1.1\r\nHost: localhost\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nCookie: a=b\r\n\r\n') // gitleaks:allow
  const data = await new Promise((resolve) => {
    let buf = ''
    sock.on('data', (d) => {
      buf += d
      if (buf.includes('\r\n\r\n') && !buf.includes('echo:')) sock.write('ping')
      if (buf.includes('echo:ping')) resolve(buf)
    })
  })
  assert.match(data, /^HTTP\/1\.1 101 Switching Protocols/)
  const up = bh.seen.find(r => r.upgrade)
  assert.equal(up.url, '/api/v1/ws/events?tenant=g1')
  assert.equal(up.headers.upgrade, 'websocket')
  assert.equal(up.headers.cookie, 'a=b')
})

test('upgrade que no es WebSocket se rechaza', async (t) => {
  const { url } = await setup(t)
  const sock = net.connect(Number(new URL(url).port), '127.0.0.1')
  t.after(() => sock.destroy())
  sock.write('GET / HTTP/1.1\r\nHost: x\r\nUpgrade: h2c\r\nConnection: Upgrade\r\n\r\n')
  const data = await new Promise(resolve => sock.once('data', d => resolve(String(d))))
  assert.match(data, /^HTTP\/1\.1 400/)
})

test('/__ai/health y /__ai/inject.js', async (t) => {
  const { url } = await setup(t)
  const health = await fetch(`${url}/__ai/health`)
  assert.deepEqual(await health.json(), { ok: true, model: 'gemini-test', keySet: true })
  const js = await fetch(`${url}/__ai/inject.js`)
  assert.equal(js.status, 200)
  assert.equal(js.headers.get('cache-control'), 'no-cache')
  assert.match(js.headers.get('content-type'), /javascript/)
  assert.match(await js.text(), /MutationObserver/)
  const css = await fetch(`${url}/__ai/inject.css`)
  assert.match(css.headers.get('content-type'), /text\/css/)
  assert.equal((await fetch(`${url}/__ai/nope`)).status, 404)
})

test('/__ai/fill: devuelve la propuesta validada con foto vía og:image', async (t) => {
  const { url, geminiCalls } = await setup(t)
  const res = await fill(url, { prompt: 'taladro bosch 12v', tags: ['Herramientas', 'Garaje, Trastero', 5] })
  assert.equal(res.status, 200)
  const body = await res.json()
  assert.equal(body.name, 'Bosch GSR 12V-15')
  assert.deepEqual(body.tags, ['Herramientas', 'Taladro', 'Bosch'])
  assert.equal(body.price.amount, 89.9)
  assert.match(body.image.dataUrl, /^data:image\/png;base64,/)
  assert.match(body.image.source, /\/photo\.png$/)
  assert.equal(body.sources.length, 1)

  const call = geminiCalls[0]
  assert.equal(call.url, '/v1beta/models/gemini-test:generateContent')
  assert.equal(call.headers['x-goog-api-key'], 'test-key')
  assert.deepEqual(call.body.tools, [{ google_search: {} }])
  assert.equal(call.body.generationConfig.temperature, 0.2)
  const prompt = call.body.contents[0].parts[0].text
  assert.match(prompt, /The user describes an item: """taladro bosch 12v"""/)
  // Las comas de una etiqueta no pueden partir la lista de contexto.
  assert.match(prompt, /Existing tags in the app: Herramientas, Garaje  Trastero\./)
})

test('/__ai/fill: 401 sin sesión válida en BravoHome y no llama a Gemini', async (t) => {
  const { url, geminiCalls } = await setup(t)
  assert.equal((await fill(url, { prompt: 'x' }, { cookie: 'bravohome.session=forged' })).status, 401)
  assert.equal((await fill(url, { prompt: 'x' }, { cookie: '' })).status, 401)
  assert.equal((await fill(url, { prompt: 'x' }, { cookie: '', authorization: 'Bearer bh_valid' })).status, 200)
  assert.equal(geminiCalls.length, 1)
})

test('/__ai/fill: valida método, tipo, tamaño, prompt y origen', async (t) => {
  const { url } = await setup(t)
  assert.equal((await fetch(`${url}/__ai/fill`)).status, 405)
  assert.equal((await fill(url, 'x', { 'content-type': 'text/plain' })).status, 415)
  assert.equal((await fill(url, '{bad json')).status, 400)
  assert.equal((await fill(url, { prompt: '' })).status, 400)
  assert.equal((await fill(url, { prompt: 'a'.repeat(2001) })).status, 400)
  assert.equal((await fill(url, { prompt: 'x', tags: ['a'.repeat(101 * 1024)] })).status, 413)
  assert.equal((await fill(url, { prompt: 'x' }, { origin: 'https://evil.test' })).status, 403)
})

test('/__ai/fill: 503 sin GEMINI_API_KEY', async (t) => {
  const { url } = await setup(t, { key: '' })
  assert.equal((await fill(url, { prompt: 'x' })).status, 503)
})

test('/__ai/fill: error del proveedor -> 502 genérico sin reenviar su cuerpo', async (t) => {
  const { url } = await setup(t, {
    gemini: (req, res) => {
      res.writeHead(400, { 'content-type': 'application/json' })
      res.end('{"error":{"message":"API key leaked-secret invalid"}}')
    },
  })
  const res = await fill(url, { prompt: 'x' })
  assert.equal(res.status, 502)
  const text = await res.text()
  assert.doesNotMatch(text, /leaked-secret/)
})

test('/__ai/fill: salida del modelo no JSON -> 502', async (t) => {
  const { url } = await setup(t, {
    gemini: (req, res) => {
      res.writeHead(200, { 'content-type': 'application/json' })
      res.end(JSON.stringify({ candidates: [{ content: { parts: [{ text: 'I cannot help with that' }] } }] }))
    },
  })
  assert.equal((await fill(url, { prompt: 'x' })).status, 502)
})

test('/__ai/fill: rate limit por IP con Retry-After', async (t) => {
  const { url } = await setup(t, { rateMax: 2 })
  assert.equal((await fill(url, { prompt: 'x' })).status, 200)
  assert.equal((await fill(url, { prompt: 'x' })).status, 200)
  const res = await fill(url, { prompt: 'x' })
  assert.equal(res.status, 429)
  assert.ok(Number(res.headers.get('retry-after')) >= 1)
})
