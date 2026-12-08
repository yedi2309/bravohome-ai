'use strict'
/**
 * Arnés E2E del sidecar (Fase 9): arranca bravohome-ai delante de la
 * instancia de BravoHome de los E2E con un Gemini falso en 127.0.0.1, que
 * responde una ficha fija y sirve una foto PNG real.
 *
 *   BRAVOHOME_E2E_URL      BravoHome (por defecto http://localhost:7745)
 *   BRAVOHOME_E2E_SIDECAR_PORT  puerto del sidecar (por defecto 7746)
 *
 * Solo para tests: la guardia SSRF se relaja únicamente para 127.0.0.1, el
 * origen del Gemini falso; el resto de direcciones privadas sigue bloqueado.
 */
const http = require('node:http')
const zlib = require('node:zlib')
const { createSidecar, isBlockedAddress } = require('../../bravohome-ai/server.js')

const upstream = process.env.BRAVOHOME_E2E_URL || 'http://localhost:7745'
const port = Number(process.env.BRAVOHOME_E2E_SIDECAR_PORT || 7746)

/** png crea un PNG RGB válido de w x h con ruido (> 5 KB comprimido). */
function png(w, h) {
  const crcTable = Array.from({ length: 256 }, (_, n) => {
    let c = n
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xEDB88320 ^ (c >>> 1) : c >>> 1
    return c >>> 0
  })
  const crc = (buf) => {
    let c = 0xFFFFFFFF
    for (const b of buf) c = crcTable[(c ^ b) & 0xFF] ^ (c >>> 8)
    return (c ^ 0xFFFFFFFF) >>> 0
  }
  const chunk = (type, data) => {
    const len = Buffer.alloc(4)
    len.writeUInt32BE(data.length)
    const td = Buffer.concat([Buffer.from(type, 'latin1'), data])
    const sum = Buffer.alloc(4)
    sum.writeUInt32BE(crc(td))
    return Buffer.concat([len, td, sum])
  }
  const ihdr = Buffer.alloc(13)
  ihdr.writeUInt32BE(w, 0)
  ihdr.writeUInt32BE(h, 4)
  ihdr[8] = 8 // profundidad
  ihdr[9] = 2 // RGB
  const raw = Buffer.alloc((w * 3 + 1) * h)
  let seed = 42
  for (let y = 0; y < h; y++) {
    raw[y * (w * 3 + 1)] = 0
    for (let x = 0; x < w * 3; x++) {
      seed = (seed * 1103515245 + 12345) & 0x7FFFFFFF
      raw[y * (w * 3 + 1) + 1 + x] = seed >> 16
    }
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]),
    chunk('IHDR', ihdr),
    chunk('IDAT', zlib.deflateSync(raw)),
    chunk('IEND', Buffer.alloc(0)),
  ])
}

const photo = png(64, 64)

const fake = http.createServer((req, res) => {
  if (req.url === '/photo.png') {
    res.writeHead(200, { 'content-type': 'image/png' })
    return res.end(photo)
  }
  req.resume()
  req.on('end', () => {
    const base = `http://127.0.0.1:${fake.address().port}`
    const product = {
      name: 'Taladro Bosch GSR 12V-15',
      description: 'Taladro atornillador compacto de 12 V con dos baterías.',
      manufacturer: 'Bosch',
      modelNumber: '0601868109',
      // Electronics existe en toda colección nueva; Bricolaje IA no.
      tags: ['electronics', 'Bricolaje IA'],
      price: { amount: 89.9, currency: 'EUR', store: 'Amazon', url: `${base}/p` },
      imageUrls: [`${base}/photo.png`],
      productPageUrls: [],
    }
    res.writeHead(200, { 'content-type': 'application/json' })
    res.end(JSON.stringify({
      candidates: [{
        content: { parts: [{ text: `\`\`\`json\n${JSON.stringify(product)}\n\`\`\`` }] },
        groundingMetadata: { groundingChunks: [{ web: { uri: 'https://www.amazon.es/dp/test', title: 'amazon.es' } }] },
      }],
    }))
  })
})

fake.listen(0, '127.0.0.1', () => {
  const sidecar = createSidecar({
    port, bravohomeUrl: upstream.replace(/\/+$/, ''), geminiApiKey: 'e2e-fake-key', geminiModel: 'gemini-e2e',
    country: 'Spain', currency: 'EUR', preferredShop: 'amazon.es',
  }, {
    geminiBaseUrl: `http://127.0.0.1:${fake.address().port}`,
    policy: ip => ip !== '127.0.0.1' && isBlockedAddress(ip),
  })
  sidecar.listen(port, () => process.stdout.write(`sidecar e2e on :${port} -> ${upstream}\n`))
  const stop = () => {
    sidecar.closeAllConnections()
    sidecar.close()
    fake.close()
    process.exit(0)
  }
  process.on('SIGTERM', stop)
  process.on('SIGINT', stop)
})
