'use strict'
/**
 * bravohome-ai — sidecar opcional (sección 6.1 de la especificación).
 *
 * Proxy HTTP + WebSocket delante de BravoHome que:
 *   - inyecta <script src="/__ai/inject.js" defer> en cada respuesta HTML;
 *   - expone GET /__ai/health, GET /__ai/inject.js, GET /__ai/inject.css y
 *     POST /__ai/fill (Gemini + Google Search) para rellenar el modal de
 *     creación de artículos.
 *
 * Node 22, sin dependencias. Controles de seguridad (ADR-018):
 *   - /__ai/fill exige una sesión válida en BravoHome (GET /api/v1/users/self
 *     reenviando Cookie y Authorization), mismo origen, cuerpo <= 100 KB,
 *     prompt <= 2000 caracteres y límite de peticiones por IP (OWASP LLM10).
 *   - El texto del usuario va entre delimitadores y la respuesta del modelo se
 *     valida campo a campo; nunca dispara escrituras (OWASP LLM01/LLM05).
 *   - Toda descarga saliente (fotos, páginas de producto) pasa por una guardia
 *     SSRF que resuelve DNS y bloquea loopback, RFC 1918, link-local, CGNAT,
 *     bogons, metadatos cloud y prefijos DNS64/NAT64, también tras cada
 *     redirección (OWASP API7).
 */

const http = require('node:http')
const https = require('node:https')
const net = require('node:net')
const tls = require('node:tls')
const dns = require('node:dns')
const fs = require('node:fs')
const path = require('node:path')

// --- Configuración -----------------------------------------------------------

const DEFAULTS = Object.freeze({
  port: 8080,
  bravohomeUrl: 'http://bravohome:7745',
  geminiModel: 'gemini-3.8-flash',
  country: 'Spain',
  currency: 'EUR',
  preferredShop: 'amazon.es',
})

const LIMITS = Object.freeze({
  fillBody: 100 * 1024, // cuerpo de /__ai/fill
  promptChars: 2000, // API4 / LLM10
  tags: 200, // etiquetas existentes enviadas como contexto
  tagChars: 64,
  authTimeout: 5_000,
  geminiTimeout: 120_000,
  fetchTimeout: 10_000,
  imageMin: 5 * 1024,
  imageMax: 8 * 1024 * 1024,
  pageMax: 2 * 1024 * 1024, // HTML de una página de producto
  htmlInject: 16 * 1024 * 1024, // HTML mayor se transmite sin inyectar
  redirects: 3,
  imageUrls: 4,
  pages: 8,
  rateWindow: 60_000,
  rateMax: 10, // peticiones a /__ai/fill por IP y minuto
})

/** loadConfig lee las variables de entorno de la sección 7.2. */
function loadConfig(env = process.env) {
  const port = Number.parseInt(env.PORT ?? '', 10)
  const cfg = {
    port: Number.isInteger(port) && port > 0 && port < 65536 ? port : DEFAULTS.port,
    bravohomeUrl: (env.BRAVOHOME_URL || DEFAULTS.bravohomeUrl).replace(/\/+$/, ''),
    geminiApiKey: readSecret(env, 'GEMINI_API_KEY'),
    geminiModel: env.GEMINI_MODEL || DEFAULTS.geminiModel,
    country: env.AI_COUNTRY || DEFAULTS.country,
    currency: (env.AI_CURRENCY || DEFAULTS.currency).toUpperCase(),
    preferredShop: env.AI_PREFERRED_SHOP || DEFAULTS.preferredShop,
    // TRUST_PROXY=true solo si al sidecar únicamente llega un proxy inverso
    // propio (p. ej. el de Synology DSM) que fija X-Forwarded-For/-Proto.
    trustProxy: /^(1|true|yes)$/i.test(env.TRUST_PROXY ?? ''),
  }
  const u = new URL(cfg.bravohomeUrl)
  if (u.protocol !== 'http:' && u.protocol !== 'https:') {
    throw new Error('BRAVOHOME_URL must be http(s)')
  }
  if (!/^[\w.-]{1,100}$/.test(cfg.geminiModel)) throw new Error('GEMINI_MODEL is not a valid model id')
  if (!/^[A-Z]{3}$/.test(cfg.currency)) throw new Error('AI_CURRENCY must be an ISO 4217 code')
  return cfg
}

/** readSecret admite VAR y VAR_FILE (secretos Docker); el fichero gana. */
function readSecret(env, name) {
  const file = env[`${name}_FILE`]
  if (file) return fs.readFileSync(file, 'utf8').trim()
  return (env[name] || '').trim()
}

// --- Guardia SSRF --------------------------------------------------------------

const blocked = new net.BlockList()
for (const [net4, bits] of [
  ['0.0.0.0', 8], ['10.0.0.0', 8], ['100.64.0.0', 10], ['127.0.0.0', 8],
  ['169.254.0.0', 16], ['172.16.0.0', 12], ['192.0.0.0', 24], ['192.0.2.0', 24],
  ['192.88.99.0', 24], ['192.168.0.0', 16], ['198.18.0.0', 15], ['198.51.100.0', 24],
  ['203.0.113.0', 24], ['224.0.0.0', 4], ['240.0.0.0', 4],
]) blocked.addSubnet(net4, bits, 'ipv4')
for (const [net6, bits] of [
  ['::', 128], ['::1', 128], ['::', 96], // no especificada, loopback, IPv4-compatible
  ['64:ff9b::', 96], ['64:ff9b:1::', 48], // DNS64 / NAT64
  ['100::', 64], ['2001::', 32], ['2001:db8::', 32], ['2002::', 16], // descarte, Teredo, doc, 6to4
  ['fc00::', 7], ['fe80::', 10], ['fec0::', 10], ['ff00::', 8], // ULA (incl. fd00:ec2::254), link-local, multicast
]) blocked.addSubnet(net6, bits, 'ipv6')

/** isBlockedAddress indica si una IP literal no es pública. */
function isBlockedAddress(ip) {
  const family = net.isIP(ip)
  if (family === 4) return blocked.check(ip, 'ipv4')
  if (family === 6) {
    const lower = ip.toLowerCase()
    // IPv4 mapeada (::ffff:a.b.c.d o ::ffff:7f00:1): se evalúa como IPv4.
    const mapped = /^(?:0{0,4}:){0,5}:?ffff:(.+)$/.exec(lower)
    if (mapped) {
      const tail = mapped[1]
      if (net.isIPv4(tail)) return blocked.check(tail, 'ipv4')
      const m = /^([0-9a-f]{1,4}):([0-9a-f]{1,4})$/.exec(tail)
      if (m) {
        const hi = Number.parseInt(m[1], 16)
        const lo = Number.parseInt(m[2], 16)
        return blocked.check(`${hi >> 8}.${hi & 255}.${lo >> 8}.${lo & 255}`, 'ipv4')
      }
      return true
    }
    return blocked.check(lower, 'ipv6')
  }
  return true // no es una IP: se trata como bloqueada
}

class SSRFError extends Error {
  constructor(message) {
    super(message)
    this.name = 'SSRFError'
  }
}

/**
 * guardedLookup sustituye a dns.lookup en los agentes salientes: resuelve
 * todas las direcciones y falla si alguna no es pública (evita DNS rebinding
 * entre la comprobación y la conexión, porque la conexión usa este resultado).
 */
function makeGuardedLookup(policy, resolver = dns.lookup) {
  return function guardedLookup(hostname, options, callback) {
    if (typeof options === 'function') {
      callback = options
      options = {}
    }
    resolver(hostname, { ...options, all: true, verbatim: true }, (err, addresses) => {
      if (err) return callback(err)
      const list = Array.isArray(addresses) ? addresses : [{ address: addresses, family: net.isIP(addresses) }]
      if (list.length === 0) return callback(new SSRFError(`no address for ${hostname}`))
      const bad = list.find(a => policy(a.address))
      if (bad) return callback(new SSRFError(`blocked address ${bad.address} for ${hostname}`))
      if (options.all) return callback(null, list)
      return callback(null, list[0].address, list[0].family)
    })
  }
}

/**
 * guardedGet descarga una URL pública con límite de tamaño, timeout y
 * redirecciones revalidadas. Devuelve { url, status, headers, body }.
 */
async function guardedGet(rawUrl, opts = {}) {
  const policy = opts.policy ?? isBlockedAddress
  const resolver = opts.resolver ?? dns.lookup
  const maxBytes = opts.maxBytes ?? LIMITS.imageMax
  const timeout = opts.timeout ?? LIMITS.fetchTimeout
  const deadline = Date.now() + timeout
  let current = rawUrl
  for (let hop = 0; hop <= LIMITS.redirects; hop++) {
    const u = parsePublicUrl(current)
    if (!u) throw new SSRFError('only http(s) URLs without credentials are allowed')
    const host = u.hostname.replace(/^\[|\]$/g, '')
    if (net.isIP(host) && policy(host)) throw new SSRFError(`blocked address ${host}`)
    const res = await requestOnce(u, {
      lookup: makeGuardedLookup(policy, resolver),
      timeout: Math.max(1, deadline - Date.now()),
      maxBytes,
      accept: opts.accept,
    })
    if (res.status >= 300 && res.status < 400 && res.headers.location) {
      current = new URL(res.headers.location, u).toString()
      continue
    }
    return { ...res, url: u.toString() }
  }
  throw new Error('too many redirects')
}

/** parsePublicUrl acepta solo http(s), sin usuario/contraseña. */
function parsePublicUrl(raw) {
  if (typeof raw !== 'string' || raw.length > 2048) return null
  let u
  try {
    u = new URL(raw)
  }
  catch {
    return null
  }
  if (u.protocol !== 'http:' && u.protocol !== 'https:') return null
  if (u.username || u.password) return null
  return u
}

function requestOnce(u, { lookup, timeout, maxBytes, accept }) {
  return new Promise((resolve, reject) => {
    const mod = u.protocol === 'https:' ? https : http
    const req = mod.request(u, {
      method: 'GET',
      lookup,
      agent: false,
      headers: {
        'user-agent': 'Mozilla/5.0 (compatible; bravohome-ai/1.0)',
        accept: accept ?? '*/*',
        'accept-encoding': 'identity',
      },
    }, (res) => {
      const status = res.statusCode ?? 0
      if (status >= 300 && status < 400) {
        res.resume()
        return resolve({ status, headers: res.headers, body: Buffer.alloc(0) })
      }
      const declared = Number.parseInt(res.headers['content-length'] ?? '', 10)
      if (Number.isFinite(declared) && declared > maxBytes) {
        res.destroy()
        return reject(new Error('response too large'))
      }
      const chunks = []
      let size = 0
      res.on('data', (c) => {
        size += c.length
        if (size > maxBytes) {
          res.destroy()
          reject(new Error('response too large'))
          return
        }
        chunks.push(c)
      })
      res.on('end', () => resolve({ status, headers: res.headers, body: Buffer.concat(chunks) }))
      res.on('error', reject)
    })
    req.setTimeout(timeout, () => req.destroy(new Error('timeout')))
    req.on('error', reject)
    req.end()
  })
}

// --- Imágenes -------------------------------------------------------------------

/** sniffImage identifica el formato por sus bytes mágicos (nunca SVG). */
function sniffImage(buf) {
  if (buf.length < 12) return null
  if (buf[0] === 0xFF && buf[1] === 0xD8 && buf[2] === 0xFF) return 'image/jpeg'
  if (buf.subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A]))) return 'image/png'
  if (buf.toString('latin1', 0, 4) === 'RIFF' && buf.toString('latin1', 8, 12) === 'WEBP') return 'image/webp'
  if (buf.toString('latin1', 0, 6) === 'GIF87a' || buf.toString('latin1', 0, 6) === 'GIF89a') return 'image/gif'
  if (buf.toString('latin1', 4, 8) === 'ftyp') {
    const brand = buf.toString('latin1', 8, 12)
    if (brand === 'avif' || brand === 'avis') return 'image/avif'
  }
  return null
}

/** fetchImage descarga una foto (5 KB..8 MB) y la devuelve como data URL. */
async function fetchImage(url, opts = {}) {
  const res = await guardedGet(url, { ...opts, maxBytes: LIMITS.imageMax, accept: 'image/avif,image/webp,image/png,image/jpeg,image/*;q=0.8' })
  if (res.status !== 200) throw new Error(`status ${res.status}`)
  const ctype = String(res.headers['content-type'] ?? '').toLowerCase()
  if (ctype.includes('svg')) throw new Error('svg not allowed')
  if (res.body.length < LIMITS.imageMin) throw new Error('image too small')
  const mime = sniffImage(res.body)
  if (!mime) throw new Error('not a supported image')
  return { dataUrl: `data:${mime};base64,${res.body.toString('base64')}`, source: res.url }
}

const META_IMAGE_KEYS = new Set(['og:image', 'og:image:secure_url', 'twitter:image', 'twitter:image:src'])

/** extractMetaImages devuelve las URLs og:image / twitter:image de un HTML. */
function extractMetaImages(html, baseUrl) {
  const out = []
  for (const tag of html.match(/<meta\b[^>]*>/gi) ?? []) {
    const attrs = {}
    for (const m of tag.matchAll(/([\w:-]+)\s*=\s*("([^"]*)"|'([^']*)'|([^\s"'>]+))/g)) {
      attrs[m[1].toLowerCase()] = m[3] ?? m[4] ?? m[5] ?? ''
    }
    const key = (attrs.property ?? attrs.name ?? '').toLowerCase()
    if (!META_IMAGE_KEYS.has(key) || !attrs.content) continue
    try {
      const abs = new URL(decodeEntities(attrs.content.trim()), baseUrl).toString()
      if (parsePublicUrl(abs) && !out.includes(abs)) out.push(abs)
    }
    catch { /* URL inválida */ }
  }
  return out
}

function decodeEntities(s) {
  return s.replace(/&(amp|lt|gt|quot|#39|#x27);/g, (_, e) => ({ amp: '&', lt: '<', gt: '>', quot: '"', '#39': "'", '#x27': "'" })[e])
}

/**
 * findProductImage prueba hasta 4 imageUrls directas y, si ninguna sirve,
 * extrae og:image/twitter:image de hasta 8 páginas de producto.
 */
async function findProductImage(product, groundingUris, opts = {}) {
  for (const url of product.imageUrls.slice(0, LIMITS.imageUrls)) {
    try {
      return await fetchImage(url, opts)
    }
    catch { /* siguiente candidata */ }
  }
  const pages = []
  for (const p of [product.price?.url, ...product.productPageUrls, ...groundingUris]) {
    if (p && !pages.includes(p)) pages.push(p)
  }
  for (const page of pages.slice(0, LIMITS.pages)) {
    try {
      const res = await guardedGet(page, { ...opts, maxBytes: LIMITS.pageMax, accept: 'text/html,application/xhtml+xml' })
      if (res.status !== 200 || !/html/i.test(String(res.headers['content-type'] ?? ''))) continue
      for (const img of extractMetaImages(res.body.toString('utf8'), res.url).slice(0, 2)) {
        try {
          return await fetchImage(img, opts)
        }
        catch { /* siguiente */ }
      }
    }
    catch { /* siguiente página */ }
  }
  return null
}

// --- Gemini ---------------------------------------------------------------------

/** buildPrompt reproduce la plantilla exacta de la sección 6.1. */
function buildPrompt({ userPrompt, existingTags, today, country, currency, preferredShop }) {
  // El texto del usuario va entre """: se neutralizan los delimitadores que
  // contenga para que no pueda cerrar el bloque (OWASP LLM01).
  // Un " al principio o al final se separa con un espacio para que no se
  // funda con el delimitador.
  let safePrompt = String(userPrompt).replace(/"{2,}/g, '"')
  if (safePrompt.startsWith('"')) safePrompt = ` ${safePrompt}`
  if (safePrompt.endsWith('"')) safePrompt = `${safePrompt} `
  return `Today is ${today}. You help catalogue items in a home inventory app.
The user describes an item: """${safePrompt}"""

Use Google Search to identify the exact product and find what it costs NEW today in ${country}, in ${currency}.
Prefer ${preferredShop}; otherwise use another well-known shop selling in ${country}. Use the price the shop shows today, not the launch price.
Existing tags in the app: ${existingTags.length ? existingTags.join(', ') : '(none)'}.
Reuse existing tags (exact spelling) when they fit; only invent short new ones when needed.

Reply with ONLY one JSON object and nothing else:
{
  "name": "short product name",
  "description": "1-3 sentences with the key specs, max 900 characters, in the same language as the user's description",
  "manufacturer": "brand",
  "modelNumber": "model / part number or empty string",
  "tags": ["at least 3, at most 6 tags"],
  "price": {"amount": 123.45, "currency": "${currency}", "store": "shop name", "url": "product page URL"},
  "imageUrls": ["up to 4 direct URLs to product photos (.jpg/.png/.webp), from the manufacturer or a shop"],
  "productPageUrls": ["up to 4 product page URLs"]
}
If you cannot find a price, set "price" to null.`
}

/** extractJSONObject toma el primer objeto JSON del texto del modelo. */
function extractJSONObject(text) {
  const cleaned = String(text).replace(/```(?:json)?/gi, '')
  const start = cleaned.indexOf('{')
  const end = cleaned.lastIndexOf('}')
  if (start < 0 || end <= start) throw new Error('no JSON object in model output')
  const value = JSON.parse(cleaned.slice(start, end + 1))
  if (value === null || typeof value !== 'object' || Array.isArray(value)) throw new Error('model output is not an object')
  return value
}

const str = (v, max) => (typeof v === 'string' ? v.replace(/[\u0000-\u0008\u000B\u000C\u000E-\u001F\u007F]/g, '').trim().slice(0, max) : '')
const urlList = (v, max) => (Array.isArray(v) ? v : [])
  .map(x => (typeof x === 'string' ? x.trim() : ''))
  .filter(x => parsePublicUrl(x))
  .filter((x, i, a) => a.indexOf(x) === i)
  .slice(0, max)

/**
 * sanitizeProduct valida la salida del modelo (OWASP LLM05): tipos, longitudes,
 * precio numérico finito y URLs http(s).
 */
function sanitizeProduct(raw, currency) {
  const tags = []
  for (const t of Array.isArray(raw.tags) ? raw.tags : []) {
    const s = str(t, LIMITS.tagChars)
    if (s && !tags.some(x => x.toLowerCase() === s.toLowerCase())) tags.push(s)
    if (tags.length === 6) break
  }
  let price = null
  if (raw.price && typeof raw.price === 'object') {
    const amount = typeof raw.price.amount === 'string' ? Number(raw.price.amount.replace(',', '.')) : raw.price.amount
    if (typeof amount === 'number' && Number.isFinite(amount) && amount >= 0 && amount < 1e9) {
      const cur = str(raw.price.currency, 3).toUpperCase()
      price = {
        amount: Math.round(amount * 100) / 100,
        currency: /^[A-Z]{3}$/.test(cur) ? cur : currency,
        store: str(raw.price.store, 255),
        url: parsePublicUrl(str(raw.price.url, 2048)) ? str(raw.price.url, 2048) : '',
      }
    }
  }
  return {
    name: str(raw.name, 255),
    description: str(raw.description, 900),
    manufacturer: str(raw.manufacturer, 255),
    modelNumber: str(raw.modelNumber, 255),
    tags,
    price,
    imageUrls: urlList(raw.imageUrls, LIMITS.imageUrls),
    productPageUrls: urlList(raw.productPageUrls, 4),
  }
}

/** parseGemini devuelve { product, sources } a partir de generateContent. */
function parseGemini(body, currency) {
  const cand = body?.candidates?.[0]
  const text = (cand?.content?.parts ?? []).map(p => (typeof p?.text === 'string' ? p.text : '')).join('')
  const product = sanitizeProduct(extractJSONObject(text), currency)
  if (!product.name) throw new Error('model output has no name')
  const sources = []
  for (const chunk of cand?.groundingMetadata?.groundingChunks ?? []) {
    const uri = str(chunk?.web?.uri, 2048)
    if (parsePublicUrl(uri) && !sources.some(s => s.uri === uri)) {
      sources.push({ title: str(chunk?.web?.title, 255), uri })
    }
    if (sources.length === 8) break
  }
  return { product, sources }
}

async function callGemini(cfg, prompt, opts) {
  const base = opts.geminiBaseUrl ?? 'https://generativelanguage.googleapis.com'
  const url = `${base}/v1beta/models/${encodeURIComponent(cfg.geminiModel)}:generateContent`
  const res = await fetch(url, {
    method: 'POST',
    headers: { 'content-type': 'application/json', 'x-goog-api-key': cfg.geminiApiKey },
    body: JSON.stringify({
      contents: [{ role: 'user', parts: [{ text: prompt }] }],
      tools: [{ google_search: {} }],
      generationConfig: { temperature: 0.2 },
    }),
    signal: AbortSignal.timeout(opts.geminiTimeout ?? LIMITS.geminiTimeout),
  })
  if (!res.ok) {
    await res.body?.cancel()
    throw new UpstreamError(`gemini status ${res.status}`)
  }
  return res.json()
}

class UpstreamError extends Error {}

// --- Proxy ----------------------------------------------------------------------

const HOP_BY_HOP = new Set([
  'connection', 'keep-alive', 'proxy-authenticate', 'proxy-authorization', 'proxy-connection',
  'te', 'trailer', 'transfer-encoding', 'upgrade', 'accept-encoding',
])

const INJECT_TAG = '<script src="/__ai/inject.js" defer></script>'

/** injectScript añade el script del sidecar antes del primer </head>. */
function injectScript(html) {
  if (html.includes(INJECT_TAG)) return html
  const i = html.search(/<\/head\s*>/i)
  if (i < 0) return html
  return html.slice(0, i) + INJECT_TAG + html.slice(i)
}

function socketAddress(req) {
  return (req.socket.remoteAddress ?? '').replace(/^::ffff:/, '')
}

/**
 * clientAddress es la IP del navegador. Con TRUST_PROXY se toma la entrada más
 * a la derecha de X-Forwarded-For, la que añadió el proxy de confianza (las
 * anteriores las controla el cliente).
 */
function clientAddress(req, trustProxy = false) {
  if (trustProxy) {
    const last = String(req.headers['x-forwarded-for'] ?? '').split(',').pop().trim().replace(/^::ffff:/, '')
    if (net.isIP(last)) return last
  }
  return socketAddress(req)
}

/** clientIsHTTPS indica si el navegador usó HTTPS (directo o vía proxy de confianza). */
function clientIsHTTPS(req, trustProxy = false) {
  if (req.socket.encrypted) return true
  return trustProxy && String(req.headers['x-forwarded-proto'] ?? '').split(',')[0].trim().toLowerCase() === 'https'
}

/** upstreamHeaders copia las cabeceras del cliente para BravoHome. */
function upstreamHeaders(req, upstream, { keepUpgrade = false, trustProxy = false } = {}) {
  const out = {}
  const connectionTokens = String(req.headers.connection ?? '').toLowerCase().split(',').map(s => s.trim())
  for (const [k, v] of Object.entries(req.headers)) {
    const key = k.toLowerCase()
    if (keepUpgrade && (key === 'upgrade' || key === 'connection')) continue
    if (HOP_BY_HOP.has(key) || connectionTokens.includes(key)) continue
    if (key === 'x-forwarded-for' || key === 'x-forwarded-host' || key === 'x-forwarded-proto' || key === 'x-real-ip') continue
    out[key] = v
  }
  out.host = upstream.host
  const prior = req.headers['x-forwarded-for']
  // BravoHome toma la entrada más a la derecha: la IP real del navegador.
  out['x-forwarded-for'] = trustProxy
    ? clientAddress(req, true)
    : (prior ? `${prior}, ${socketAddress(req)}` : socketAddress(req))
  out['x-forwarded-host'] = req.headers.host ?? ''
  out['x-forwarded-proto'] = clientIsHTTPS(req, trustProxy) ? 'https' : 'http'
  if (keepUpgrade) {
    out.connection = 'Upgrade'
    out.upgrade = req.headers.upgrade
  }
  return out
}

function proxyRequest(req, res, cfg, log) {
  const upstream = new URL(cfg.bravohomeUrl)
  const mod = upstream.protocol === 'https:' ? https : http
  const preq = mod.request({
    protocol: upstream.protocol,
    hostname: upstream.hostname,
    port: upstream.port || (upstream.protocol === 'https:' ? 443 : 80),
    method: req.method,
    path: req.url,
    headers: upstreamHeaders(req, upstream, { trustProxy: cfg.trustProxy }),
  }, (pres) => {
    const headers = { ...pres.headers }
    for (const h of Object.keys(headers)) {
      if (HOP_BY_HOP.has(h)) delete headers[h]
    }
    const ctype = String(pres.headers['content-type'] ?? '').toLowerCase()
    const encoded = pres.headers['content-encoding'] && pres.headers['content-encoding'] !== 'identity'
    if (!ctype.startsWith('text/html') || encoded || req.method === 'HEAD') {
      res.writeHead(pres.statusCode ?? 502, headers)
      pres.pipe(res)
      return
    }
    const chunks = []
    let size = 0
    let streaming = false
    pres.on('data', (c) => {
      if (streaming) return
      size += c.length
      chunks.push(c)
      if (size > LIMITS.htmlInject) {
        // HTML anómalo por tamaño: se transmite sin modificar.
        streaming = true
        res.writeHead(pres.statusCode ?? 502, headers)
        for (const b of chunks) res.write(b)
        pres.pipe(res)
      }
    })
    pres.on('end', () => {
      if (streaming) return
      const body = Buffer.from(injectScript(Buffer.concat(chunks).toString('utf8')), 'utf8')
      delete headers['content-encoding']
      delete headers.etag
      headers['content-length'] = String(body.length)
      res.writeHead(pres.statusCode ?? 502, headers)
      res.end(body)
    })
    pres.on('error', () => res.destroy())
  })
  preq.on('error', (err) => {
    log('warn', 'upstream error', { error: err.code ?? err.message })
    if (!res.headersSent) sendJSON(res, 502, { error: 'bad gateway' })
    else res.destroy()
  })
  req.pipe(preq)
}

/** proxyUpgrade puentea un WebSocket con un socket TCP/TLS crudo. */
function proxyUpgrade(req, socket, head, cfg, log, bridges) {
  socket.on('error', () => {})
  bridges.add(socket)
  socket.on('close', () => bridges.delete(socket))
  if (String(req.headers.upgrade ?? '').toLowerCase() !== 'websocket') {
    socket.end('HTTP/1.1 400 Bad Request\r\nConnection: close\r\n\r\n')
    return
  }
  const upstream = new URL(cfg.bravohomeUrl)
  const secure = upstream.protocol === 'https:'
  const port = Number(upstream.port || (secure ? 443 : 80))
  const onConnect = () => {
    const headers = upstreamHeaders(req, upstream, { keepUpgrade: true, trustProxy: cfg.trustProxy })
    let raw = `${req.method} ${req.url} HTTP/1.1\r\n`
    for (const [k, v] of Object.entries(headers)) {
      for (const value of Array.isArray(v) ? v : [v]) raw += `${k}: ${String(value).replace(/[\r\n]/g, '')}\r\n`
    }
    upstreamSocket.write(`${raw}\r\n`)
    if (head?.length) upstreamSocket.write(head)
    upstreamSocket.pipe(socket)
    socket.pipe(upstreamSocket)
  }
  const upstreamSocket = secure
    ? tls.connect({ host: upstream.hostname, port, servername: upstream.hostname }, onConnect)
    : net.connect({ host: upstream.hostname, port }, onConnect)
  upstreamSocket.on('error', (err) => {
    log('warn', 'websocket upstream error', { error: err.code ?? err.message })
    socket.destroy()
  })
  socket.on('close', () => upstreamSocket.destroy())
  upstreamSocket.on('close', () => socket.destroy())
}

// --- Endpoints propios ------------------------------------------------------------

function sendJSON(res, status, body, extra = {}) {
  const data = Buffer.from(JSON.stringify(body))
  res.writeHead(status, {
    'content-type': 'application/json; charset=utf-8',
    'content-length': String(data.length),
    'cache-control': 'no-store',
    'x-content-type-options': 'nosniff',
    ...extra,
  })
  res.end(data)
}

function readBody(req, max) {
  return new Promise((resolve, reject) => {
    const declared = Number.parseInt(req.headers['content-length'] ?? '', 10)
    if (Number.isFinite(declared) && declared > max) return reject(Object.assign(new Error('too large'), { status: 413 }))
    const chunks = []
    let size = 0
    req.on('data', (c) => {
      size += c.length
      if (size > max) {
        reject(Object.assign(new Error('too large'), { status: 413 }))
        req.destroy()
        return
      }
      chunks.push(c)
    })
    req.on('end', () => resolve(Buffer.concat(chunks)))
    req.on('error', reject)
  })
}

/** sameOrigin rechaza peticiones con Origin/Referer de otro sitio (CSRF). */
function sameOrigin(req) {
  const origin = req.headers.origin || req.headers.referer
  if (!origin) return true
  try {
    return new URL(origin).host.toLowerCase() === String(req.headers.host ?? '').toLowerCase()
  }
  catch {
    return false
  }
}

/** RateLimiter: ventana fija por clave (IP). */
class RateLimiter {
  constructor(max, windowMs, now = Date.now) {
    this.max = max
    this.windowMs = windowMs
    this.now = now
    this.hits = new Map()
  }

  /** take devuelve 0 si se permite o los segundos a esperar. */
  take(key) {
    const t = this.now()
    let e = this.hits.get(key)
    if (!e || t >= e.reset) {
      e = { count: 0, reset: t + this.windowMs }
      this.hits.set(key, e)
    }
    if (this.hits.size > 10_000) {
      for (const [k, v] of this.hits) if (t >= v.reset) this.hits.delete(k)
    }
    e.count++
    return e.count > this.max ? Math.max(1, Math.ceil((e.reset - t) / 1000)) : 0
  }
}

/** checkSession consulta /api/v1/users/self con las credenciales del cliente. */
async function checkSession(req, cfg) {
  const headers = { accept: 'application/json' }
  if (req.headers.cookie) headers.cookie = req.headers.cookie
  if (req.headers.authorization) headers.authorization = req.headers.authorization
  if (!headers.cookie && !headers.authorization) return false
  try {
    const res = await fetch(`${cfg.bravohomeUrl}/api/v1/users/self`, {
      headers,
      redirect: 'manual',
      signal: AbortSignal.timeout(LIMITS.authTimeout),
    })
    await res.body?.cancel()
    return res.status === 200
  }
  catch {
    return false
  }
}

async function handleFill(req, res, cfg, deps) {
  if (req.method !== 'POST') return sendJSON(res, 405, { error: 'method not allowed' }, { allow: 'POST' })
  if (!sameOrigin(req)) return sendJSON(res, 403, { error: 'cross-origin request' })
  if (!String(req.headers['content-type'] ?? '').toLowerCase().startsWith('application/json')) {
    return sendJSON(res, 415, { error: 'content-type must be application/json' })
  }
  const wait = deps.limiter.take(clientAddress(req, cfg.trustProxy))
  if (wait) return sendJSON(res, 429, { error: 'too many requests' }, { 'retry-after': String(wait) })

  let input
  try {
    input = JSON.parse((await readBody(req, LIMITS.fillBody)).toString('utf8'))
  }
  catch (err) {
    return sendJSON(res, err.status ?? 400, { error: err.status === 413 ? 'body too large' : 'invalid JSON' })
  }
  const prompt = typeof input?.prompt === 'string' ? input.prompt.trim() : ''
  if (!prompt || prompt.length > LIMITS.promptChars) {
    return sendJSON(res, 400, { error: `prompt must have 1-${LIMITS.promptChars} characters` })
  }
  const tags = (Array.isArray(input.tags) ? input.tags : [])
    .filter(t => typeof t === 'string')
    .map(t => str(t, LIMITS.tagChars).replace(/,/g, ' '))
    .filter(Boolean)
    .slice(0, LIMITS.tags)

  if (!(await deps.checkSession(req, cfg))) return sendJSON(res, 401, { error: 'unauthorized' })
  if (!cfg.geminiApiKey) return sendJSON(res, 503, { error: 'GEMINI_API_KEY is not configured' })

  const today = new Date().toISOString().slice(0, 10)
  let parsed
  try {
    const body = await deps.callGemini(cfg, buildPrompt({
      userPrompt: prompt, existingTags: tags, today,
      country: cfg.country, currency: cfg.currency, preferredShop: cfg.preferredShop,
    }), deps.options)
    parsed = parseGemini(body, cfg.currency)
  }
  catch (err) {
    deps.log('warn', 'gemini failed', { error: err.name === 'TimeoutError' ? 'timeout' : err.message })
    return sendJSON(res, 502, { error: 'AI provider error' })
  }
  const { product, sources } = parsed
  let image = null
  try {
    image = await findProductImage(product, sources.map(s => s.uri), deps.options)
  }
  catch { /* la foto es opcional */ }
  return sendJSON(res, 200, {
    name: product.name,
    description: product.description,
    manufacturer: product.manufacturer,
    modelNumber: product.modelNumber,
    tags: product.tags,
    price: product.price,
    image,
    sources,
  })
}

function serveAsset(res, buf, type) {
  res.writeHead(200, {
    'content-type': type,
    'content-length': String(buf.length),
    'cache-control': 'no-cache',
    'x-content-type-options': 'nosniff',
  })
  res.end(buf)
}

// --- Servidor ---------------------------------------------------------------------

/**
 * createSidecar construye el servidor. options solo se usa en tests:
 * geminiBaseUrl, policy (guardia SSRF), resolver (DNS), checkSession, now.
 */
function createSidecar(cfg, options = {}) {
  const log = options.log ?? defaultLog
  const injectJs = fs.readFileSync(path.join(__dirname, 'inject.js'))
  const injectCss = fs.readFileSync(path.join(__dirname, 'inject.css'))
  const deps = {
    log,
    options,
    limiter: new RateLimiter(options.rateMax ?? LIMITS.rateMax, LIMITS.rateWindow, options.now),
    checkSession: options.checkSession ?? checkSession,
    callGemini: options.callGemini ?? callGemini,
  }
  const server = http.createServer((req, res) => {
    const pathname = (req.url ?? '/').split('?')[0]
    if (pathname.startsWith('/__ai/')) {
      switch (pathname) {
        case '/__ai/health':
          return sendJSON(res, 200, { ok: true, model: cfg.geminiModel, keySet: Boolean(cfg.geminiApiKey) })
        case '/__ai/inject.js':
          return serveAsset(res, injectJs, 'application/javascript; charset=utf-8')
        case '/__ai/inject.css':
          return serveAsset(res, injectCss, 'text/css; charset=utf-8')
        case '/__ai/fill':
          return handleFill(req, res, cfg, deps).catch((err) => {
            log('error', 'fill failed', { error: err.message })
            if (!res.headersSent) sendJSON(res, 500, { error: 'internal error' })
          })
        default:
          return sendJSON(res, 404, { error: 'not found' })
      }
    }
    return proxyRequest(req, res, cfg, log)
  })
  // Los sockets WebSocket puenteados ya no pertenecen al servidor HTTP:
  // se cierran explícitamente al apagar.
  const bridges = new Set()
  server.on('upgrade', (req, socket, head) => proxyUpgrade(req, socket, head, cfg, log, bridges))
  const closeAll = server.closeAllConnections.bind(server)
  server.closeAllConnections = () => {
    closeAll()
    for (const s of bridges) s.destroy()
  }
  // Las subidas grandes (importación ZIP) atraviesan el proxy: mismo plazo
  // que el backend para backups (30 min).
  server.requestTimeout = 30 * 60 * 1000
  server.headersTimeout = 60 * 1000
  return server
}

function defaultLog(level, msg, fields = {}) {
  process.stdout.write(`${JSON.stringify({ time: new Date().toISOString(), level, service: 'bravohome-ai', msg, ...fields })}\n`)
}

if (require.main === module) {
  const cfg = loadConfig()
  const server = createSidecar(cfg)
  server.listen(cfg.port, () => {
    defaultLog('info', 'listening', { port: cfg.port, upstream: cfg.bravohomeUrl, model: cfg.geminiModel, keySet: Boolean(cfg.geminiApiKey) })
  })
  const stop = () => {
    server.close(() => process.exit(0))
    server.closeIdleConnections()
    setTimeout(() => {
      server.closeAllConnections()
      process.exit(0)
    }, 5000).unref()
  }
  process.on('SIGTERM', stop)
  process.on('SIGINT', stop)
}

module.exports = {
  DEFAULTS,
  LIMITS,
  RateLimiter,
  SSRFError,
  buildPrompt,
  createSidecar,
  extractJSONObject,
  extractMetaImages,
  fetchImage,
  findProductImage,
  guardedGet,
  injectScript,
  isBlockedAddress,
  loadConfig,
  makeGuardedLookup,
  parseGemini,
  sanitizeProduct,
  sniffImage,
}
