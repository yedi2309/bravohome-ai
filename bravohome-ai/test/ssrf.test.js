'use strict'
// Guardia SSRF del sidecar (OWASP API7, sección 8.1): IPs no públicas,
// DNS64/NAT64, metadatos cloud, esquemas y redirecciones.
const test = require('node:test')
const assert = require('node:assert/strict')
const http = require('node:http')
const { isBlockedAddress, guardedGet, fetchImage, SSRFError, makeGuardedLookup } = require('../server.js')
const { listen, close, pngBytes } = require('./helpers.js')

test('isBlockedAddress bloquea direcciones no públicas', () => {
  const blocked = [
    '127.0.0.1', '10.1.2.3', '172.16.0.1', '192.168.1.1', '100.64.0.1', '0.0.0.0',
    '169.254.169.254', // metadatos AWS/GCP/Azure
    '198.18.0.1', '224.0.0.1', '255.255.255.255',
    '::1', '::', 'fe80::1', 'fc00::1',
    'fd00:ec2::254', // metadatos AWS IPv6
    '64:ff9b::a9fe:a9fe', // DNS64 de 169.254.169.254
    '64:ff9b:1::1', // NAT64 local
    '::ffff:127.0.0.1', '::ffff:7f00:1', '::ffff:a9fe:a9fe', '::127.0.0.1',
    '2001:db8::1', '2002:7f00:1::1',
    'not-an-ip',
  ]
  for (const ip of blocked) assert.equal(isBlockedAddress(ip), true, ip)
})

test('isBlockedAddress permite direcciones públicas', () => {
  for (const ip of ['8.8.8.8', '1.1.1.1', '142.250.184.14', '2606:4700:4700::1111', '2a00:1450:4003:80e::200e']) {
    assert.equal(isBlockedAddress(ip), false, ip)
  }
})

test('guardedGet rechaza esquemas no http(s) y URLs con credenciales', async () => {
  for (const url of ['file:///etc/passwd', 'ftp://example.com/x', 'javascript:alert(1)', 'gopher://x', 'http://user:pw@example.com/', 'data:text/plain,hi']) {
    await assert.rejects(guardedGet(url), SSRFError, url)
  }
})

test('guardedGet rechaza IPs literales privadas sin conectar', async () => {
  for (const url of ['http://127.0.0.1:1/', 'http://169.254.169.254/latest/meta-data/', 'http://[::1]/', 'http://[64:ff9b::a9fe:a9fe]/', 'http://[fd00:ec2::254]/']) {
    await assert.rejects(guardedGet(url), SSRFError, url)
  }
})

test('guardedGet rechaza un nombre que resuelve a metadatos cloud (DNS)', async () => {
  const resolver = (host, opts, cb) => cb(null, [{ address: '169.254.169.254', family: 4 }])
  await assert.rejects(guardedGet('http://metadata.example/', { resolver }), /blocked address 169\.254\.169\.254/)
})

test('guardedGet rechaza si alguna de las direcciones resueltas es privada', async () => {
  const resolver = (host, opts, cb) => cb(null, [{ address: '93.184.216.34', family: 4 }, { address: '10.0.0.5', family: 4 }])
  await assert.rejects(guardedGet('http://mixed.example/', { resolver }), /blocked address 10\.0\.0\.5/)
})

test('guardedGet revalida cada redirección', async () => {
  // El primer salto está permitido (política de test); el destino de la
  // redirección resuelve a una IP de metadatos y debe bloquearse.
  const server = http.createServer((req, res) => {
    res.writeHead(302, { location: 'http://evil.example/latest/meta-data/' })
    res.end()
  })
  const base = await listen(server)
  const resolver = (host, opts, cb) => {
    if (host === 'evil.example') return cb(null, [{ address: '169.254.169.254', family: 4 }])
    return cb(null, [{ address: '127.0.0.1', family: 4 }])
  }
  const policy = ip => ip !== '127.0.0.1' && isBlockedAddress(ip)
  try {
    await assert.rejects(guardedGet(`${base}/start`, { resolver, policy }), /blocked address 169\.254\.169\.254/)
  }
  finally {
    await close(server)
  }
})

test('makeGuardedLookup respeta options.all', (t, done) => {
  const lookup = makeGuardedLookup(() => false, (h, o, cb) => cb(null, [{ address: '8.8.8.8', family: 4 }]))
  lookup('x', { all: true }, (err, list) => {
    assert.equal(err, null)
    assert.deepEqual(list, [{ address: '8.8.8.8', family: 4 }])
    done()
  })
})

test('fetchImage: acepta PNG real y rechaza SVG, HTML disfrazado, tamaños fuera de 5 KB..8 MB', async () => {
  const routes = {
    '/ok.png': ['image/png', pngBytes(8 * 1024)],
    '/tiny.png': ['image/png', pngBytes(1024)],
    '/x.svg': ['image/svg+xml', Buffer.from(`<svg xmlns="http://www.w3.org/2000/svg">${'a'.repeat(6000)}</svg>`)],
    '/fake.png': ['image/png', Buffer.from(`<html>${'a'.repeat(6000)}</html>`)],
    '/huge.png': ['image/png', null],
  }
  const server = http.createServer((req, res) => {
    const [type, body] = routes[req.url] ?? ['text/plain', Buffer.from('nf')]
    if (body === null) {
      res.writeHead(200, { 'content-type': type, 'content-length': String(9 * 1024 * 1024) })
      return res.end()
    }
    res.writeHead(200, { 'content-type': type })
    res.end(body)
  })
  const base = await listen(server)
  const opts = { policy: () => false }
  try {
    const img = await fetchImage(`${base}/ok.png`, opts)
    assert.match(img.dataUrl, /^data:image\/png;base64,/)
    assert.equal(img.source, `${base}/ok.png`)
    await assert.rejects(fetchImage(`${base}/tiny.png`, opts), /too small/)
    await assert.rejects(fetchImage(`${base}/x.svg`, opts), /svg/)
    await assert.rejects(fetchImage(`${base}/fake.png`, opts), /not a supported image/)
    await assert.rejects(fetchImage(`${base}/huge.png`, opts), /too large/)
  }
  finally {
    await close(server)
  }
})
