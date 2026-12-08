'use strict'
const http = require('node:http')
const zlib = require('node:zlib')

/** listen arranca un servidor en 127.0.0.1 con puerto libre. */
function listen(server) {
  // Se rastrean todos los sockets (también los actualizados a WebSocket, que
  // closeAllConnections no conoce) para poder cerrar sin esperas.
  const sockets = new Set()
  server.on('connection', (s) => {
    sockets.add(s)
    s.on('close', () => sockets.delete(s))
  })
  server.__sockets = sockets
  return new Promise((resolve) => {
    server.listen(0, '127.0.0.1', () => resolve(`http://127.0.0.1:${server.address().port}`))
  })
}

function close(server) {
  return new Promise((resolve) => {
    server.closeAllConnections?.()
    for (const s of server.__sockets ?? []) s.destroy()
    server.close(() => resolve())
  })
}

/** pngBytes devuelve un PNG sintético (cabecera válida) de n bytes. */
function pngBytes(n = 8 * 1024) {
  const buf = Buffer.alloc(n, 0x41)
  Buffer.from([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]).copy(buf)
  return buf
}

const VALID_COOKIE = 'bravohome.session=valid'

/**
 * fakeBravoHome simula el backend: HTML, JSON, gzip, /users/self y un
 * endpoint WebSocket que responde 101 y hace eco. Guarda las peticiones.
 */
function fakeBravoHome() {
  const seen = []
  const server = http.createServer((req, res) => {
    seen.push({ method: req.method, url: req.url, headers: req.headers })
    if (req.url === '/api/v1/users/self') {
      const ok = req.headers.cookie === VALID_COOKIE || req.headers.authorization === 'Bearer bh_valid'
      res.writeHead(ok ? 200 : 401, { 'content-type': 'application/json' })
      return res.end(ok ? '{"id":"u1"}' : '{"error":"unauthorized"}')
    }
    if (req.url === '/gzip.html') {
      const body = zlib.gzipSync('<html><head></head><body>gz</body></html>')
      res.writeHead(200, { 'content-type': 'text/html', 'content-encoding': 'gzip', 'content-length': body.length })
      return res.end(body)
    }
    if (req.url.startsWith('/api/')) {
      let body = ''
      req.on('data', (c) => { body += c })
      req.on('end', () => {
        res.writeHead(200, { 'content-type': 'application/json', etag: '"j1"' })
        res.end(JSON.stringify({ path: req.url, method: req.method, body }))
      })
      return
    }
    const html = '<!doctype html><html><head><title>BravoHome</title></HEAD><body>ñ</body></html>'
    res.writeHead(200, {
      'content-type': 'text/html; charset=utf-8',
      'content-length': Buffer.byteLength(html),
      etag: '"abc"',
      'content-security-policy': "script-src 'self'",
    })
    res.end(html)
  })
  server.on('upgrade', (req, socket) => {
    seen.push({ method: req.method, url: req.url, headers: req.headers, upgrade: true })
    socket.write('HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n')
    socket.on('data', d => socket.write(Buffer.concat([Buffer.from('echo:'), d])))
  })
  return { server, seen }
}

module.exports = { listen, close, pngBytes, fakeBravoHome, VALID_COOKIE }
