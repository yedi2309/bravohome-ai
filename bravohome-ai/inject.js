/**
 * bravohome-ai — inject.js (sección 6.2). Script cliente que el sidecar
 * inyecta en la SPA de BravoHome.
 *
 *  - Un MutationObserver detecta el modal "Crear artículo" ([role=dialog] con
 *    #photo-uploader y h2) y añade el botón "Get info with AI" y su panel.
 *  - Rellena nombre, descripción, fabricante, modelo, precio, tienda, foto y
 *    las etiquetas que ya existen, con setters nativos + eventos input/change
 *    para que Vue detecte los cambios. Las etiquetas nuevas solo se listan.
 *    Nunca guarda: la persona revisa y pulsa Crear (OWASP LLM01: la IA solo
 *    propone).
 *  - Backfill: tras el envío, busca la entidad recién creada y completa con PUT
 *    los campos de compra que el formulario no llegara a guardar.
 *
 * Sin dependencias, sin estilos ni scripts en línea (la CSP de la SPA solo
 * admite 'self'); los estilos están en /__ai/inject.css.
 */
(function () {
  'use strict'
  if (window.__bhaiLoaded) return
  window.__bhaiLoaded = true

  // El idioma se resuelve al abrir el modal: la SPA fija <html lang> al cargar i18n.
  function texts() {
    return /^es\b/i.test(document.documentElement.lang || navigator.language || '') ? ES_TEXTS : EN_TEXTS
  }
  var ES_TEXTS = {
        button: 'Obtener info con IA', placeholder: 'Describe el artículo: marca, modelo, características…',
        search: 'Buscar', searching: 'Buscando con IA…', filled: 'Formulario rellenado. Revisa los datos antes de crear.',
        error: 'No se pudo obtener información', sources: 'Fuentes', price: 'Precio', newTags: 'Etiquetas sugeridas que no existen',
        backfillOk: 'Datos de compra guardados en', backfillFail: 'No se pudieron completar los datos de compra',
        unauthorized: 'Inicia sesión de nuevo', tooMany: 'Demasiadas peticiones, espera un momento',
      }
  var EN_TEXTS = {
        button: 'Get info with AI', placeholder: 'Describe the item: brand, model, features…',
        search: 'Search', searching: 'Searching with AI…', filled: 'Form filled in. Review it before creating.',
        error: 'Could not get information', sources: 'Sources', price: 'Price', newTags: 'Suggested tags that do not exist yet',
        backfillOk: 'Purchase details saved for', backfillFail: 'Could not complete the purchase details',
        unauthorized: 'Please sign in again', tooMany: 'Too many requests, wait a moment',
      }
  var T = texts()

  var PREFS_KEY = 'bravohome/preferences/location'
  var sleep = function (ms) { return new Promise(function (r) { setTimeout(r, ms) }) }

  // --- Estilos -----------------------------------------------------------------
  if (!document.querySelector('link[data-bhai]')) {
    var link = document.createElement('link')
    link.rel = 'stylesheet'
    link.href = '/__ai/inject.css'
    link.setAttribute('data-bhai', '')
    document.head.appendChild(link)
  }

  // --- API ---------------------------------------------------------------------
  function tenant() {
    try {
      var p = JSON.parse(localStorage.getItem(PREFS_KEY) || 'null')
      return p && typeof p.collectionId === 'string' ? p.collectionId : null
    }
    catch (e) { return null }
  }

  function api(method, url, body) {
    var headers = { Accept: 'application/json' }
    var t = tenant()
    if (t) headers['X-Tenant'] = t
    if (body !== undefined) headers['Content-Type'] = 'application/json'
    return fetch(url, {
      method: method, headers: headers, credentials: 'same-origin', cache: 'no-store',
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  }

  function json(res) {
    if (!res.ok) {
      var err = new Error('HTTP ' + res.status)
      err.status = res.status
      throw err
    }
    return res.json()
  }

  // --- Relleno de controles Vue ------------------------------------------------
  /** setNative usa el setter del prototipo para que v-model vea el cambio. */
  function setNative(el, value) {
    if (!el) return
    var proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
    var desc = Object.getOwnPropertyDescriptor(proto, 'value')
    desc.set.call(el, value == null ? '' : String(value))
    el.dispatchEvent(new Event('input', { bubbles: true }))
    el.dispatchEvent(new Event('change', { bubbles: true }))
  }

  function field(dialog, selectors) {
    for (var i = 0; i < selectors.length; i++) {
      var el = dialog.querySelector(selectors[i])
      if (el) return el
    }
    return null
  }

  function waitFor(fn, timeout) {
    var end = Date.now() + (timeout || 2000)
    return new Promise(function (resolve) {
      (function tick() {
        var v = fn()
        if (v || Date.now() > end) return resolve(v || null)
        setTimeout(tick, 50)
      })()
    })
  }

  /**
   * fillTags selecciona en el combobox, una tras otra, las etiquetas
   * propuestas que ya existen en la colección y devuelve las que no existen.
   * Las nuevas no se crean: crear una etiqueta es una escritura y la IA solo
   * propone (OWASP LLM01); el panel las lista para que la persona las cree.
   */
  async function fillTags(dialog, tags, existing) {
    var known = {}
    existing.forEach(function (n) { known[n.toLowerCase()] = true })
    var found = tags.filter(function (t) { return known[t.toLowerCase()] })
    var missing = tags.filter(function (t) { return !known[t.toLowerCase()] })
    var trigger = field(dialog, ['#item-tags', 'input[role=combobox]'])
    if (!trigger || !found.length) return missing
    trigger.click()
    var listbox = await waitFor(function () { return document.querySelector('[role=listbox][aria-multiselectable=true]') })
    if (!listbox) return missing
    var box = listbox.parentElement
    var search = box && box.querySelector('input[type=search], input[role=combobox]')
    for (var i = 0; i < found.length; i++) {
      var name = found[i].toLowerCase()
      if (search) {
        setNative(search, found[i])
        await sleep(150)
      }
      var options = listbox.querySelectorAll('[role=option]')
      for (var j = 0; j < options.length; j++) {
        // La opción muestra la ruta ("Padre › Hija"): cuenta el último tramo.
        var label = options[j].textContent.trim().split('›').pop().trim().toLowerCase()
        if (label === name) {
          if (options[j].getAttribute('aria-selected') !== 'true') (options[j].querySelector('button') || options[j]).click()
          break
        }
      }
      await sleep(80)
    }
    if (search) {
      setNative(search, '')
      // Escape cierra solo la capa superior (el popover), no el diálogo.
      search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    }
    return missing
  }

  /** dataUrlToFile decodifica la foto sin fetch (la CSP no admite data: en connect-src). */
  function dataUrlToFile(dataUrl, name) {
    var m = /^data:(image\/[a-z+.-]+);base64,(.*)$/i.exec(dataUrl || '')
    if (!m || /svg/i.test(m[1])) return null
    var bin = atob(m[2])
    var bytes = new Uint8Array(bin.length)
    for (var i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
    var ext = m[1].split('/')[1].replace('jpeg', 'jpg')
    return new File([bytes], (name || 'photo').replace(/[^\w.-]+/g, '_').slice(0, 60) + '.' + ext, { type: m[1] })
  }

  function fillPhoto(dialog, image, name) {
    var input = dialog.querySelector('#photo-uploader')
    if (!input || !image || !image.dataUrl) return
    var file = dataUrlToFile(image.dataUrl, name)
    if (!file) return
    var dt = new DataTransfer()
    dt.items.add(file)
    input.files = dt.files
    input.dispatchEvent(new Event('change', { bubbles: true }))
  }

  // --- Toast -------------------------------------------------------------------
  function toast(text, kind) {
    var el = document.createElement('div')
    el.className = 'bhai-toast' + (kind === 'error' ? ' bhai-toast-error' : '')
    el.setAttribute('role', 'status')
    el.textContent = text
    document.body.appendChild(el)
    setTimeout(function () { el.remove() }, 5000)
  }

  // --- Backfill post-creación --------------------------------------------------
  function toUpdate(e) {
    var date = function (v) { return v && v.indexOf('0001-01-01') !== 0 ? String(v).slice(0, 10) : '' }
    var types = ['text', 'number', 'boolean', 'time']
    return {
      name: e.name, description: e.description, assetId: e.assetId, archived: e.archived, entityTypeId: e.entityTypeId,
      icon: e.icon, importRef: e.importRef, insured: e.insured, lifetimeWarranty: e.lifetimeWarranty,
      locationId: e.locationId, parentId: e.parentId, manufacturer: e.manufacturer, modelNumber: e.modelNumber,
      serialNumber: e.serialNumber, notes: e.notes, quantity: e.quantity,
      purchaseDate: date(e.purchaseDate), purchaseFrom: e.purchaseFrom, purchasePrice: e.purchasePrice,
      soldDate: date(e.soldDate), soldNotes: e.soldNotes, soldPrice: e.soldPrice, soldTo: e.soldTo,
      warrantyDetails: e.warrantyDetails, warrantyExpires: date(e.warrantyExpires),
      syncChildEntityLocations: e.syncChildEntityLocations, tagIds: (e.tagIds || []).slice(),
      fields: (e.fields || []).map(function (f) {
        return {
          id: f.id, name: f.name, description: f.description, type: types.indexOf(f.type) >= 0 ? f.type : 'text',
          textValue: f.textValue, numberValue: f.numberValue, booleanValue: f.booleanValue, timeValue: f.timeValue,
        }
      }),
    }
  }

  async function backfill(snapshot) {
    try {
      var found = null
      for (var i = 0; i < 30 && !found; i++) {
        await sleep(1000)
        var res = await api('GET', '/api/v1/entities?q=' + encodeURIComponent(snapshot.name) + '&pageSize=50')
        if (!res.ok) continue
        var serverNow = Date.parse(res.headers.get('Date') || '') || Date.now()
        var list = (await res.json()).items || []
        list.forEach(function (it) {
          if (it.isLocation || it.name !== snapshot.name) return
          var created = Date.parse(it.createdAt)
          if (created >= serverNow - 120000 && created >= snapshot.startedAt - 120000 && (!found || created > Date.parse(found.createdAt))) found = it
        })
      }
      if (!found) return
      var full = await json(await api('GET', '/api/v1/entities/' + encodeURIComponent(found.id)))
      var body = toUpdate(full)
      var changed = false
      // Solo se completan campos vacíos: nunca se pisa lo que la persona editó.
      if (snapshot.price && !body.purchasePrice) { body.purchasePrice = snapshot.price.amount; changed = true }
      if (snapshot.price && snapshot.price.store && !body.purchaseFrom) { body.purchaseFrom = snapshot.price.store.slice(0, 255); changed = true }
      if (snapshot.manufacturer && !body.manufacturer) { body.manufacturer = snapshot.manufacturer; changed = true }
      if (snapshot.modelNumber && !body.modelNumber) { body.modelNumber = snapshot.modelNumber; changed = true }
      if (!changed) return
      await json(await api('PUT', '/api/v1/entities/' + encodeURIComponent(found.id), body))
      toast(T.backfillOk + ' “' + full.name + '”')
    }
    catch (e) {
      toast(T.backfillFail, 'error')
    }
  }

  function watchSubmit(dialog, state) {
    var trigger = function () {
      if (!state.result) return
      var name = (field(dialog, ['[data-testid=create-name]', '#item-name']) || {}).value || ''
      if (!name.trim()) return
      var r = state.result
      state.result = null
      backfill({ name: name.trim(), price: r.price, manufacturer: r.manufacturer, modelNumber: r.modelNumber, startedAt: Date.now() })
    }
    dialog.addEventListener('submit', trigger, true)
    dialog.addEventListener('click', function (ev) {
      var btn = ev.target && ev.target.closest && ev.target.closest('footer button')
      if (!btn || btn.disabled) return
      // "Crear" (submit) o "Crear y añadir otro": el resto de botones no cuentan.
      if (btn.type === 'submit' || /another|otro/i.test(btn.textContent || '')) trigger()
    }, true)
  }

  // --- Panel -------------------------------------------------------------------
  function enhance(dialog) {
    T = texts()
    dialog.setAttribute('data-bhai', '')
    var header = dialog.querySelector('header') || dialog.querySelector('h2').parentElement
    var state = { result: null, busy: false }

    var button = document.createElement('button')
    button.type = 'button'
    button.className = 'bhai-button'
    button.textContent = '✨ ' + T.button
    button.setAttribute('aria-expanded', 'false')

    var panel = document.createElement('div')
    panel.className = 'bhai-panel'
    panel.hidden = true
    var textarea = document.createElement('textarea')
    textarea.className = 'bhai-input'
    textarea.rows = 3
    textarea.maxLength = 2000
    textarea.placeholder = T.placeholder
    textarea.setAttribute('aria-label', T.button)
    var go = document.createElement('button')
    go.type = 'button'
    go.className = 'bhai-go'
    go.textContent = T.search
    var status = document.createElement('p')
    status.className = 'bhai-status'
    status.setAttribute('role', 'status')
    var sources = document.createElement('ul')
    sources.className = 'bhai-sources'
    panel.append(textarea, go, status, sources)

    var close = header.querySelector('button:last-of-type')
    if (close && close.parentElement === header) header.insertBefore(button, close)
    else header.appendChild(button)
    header.insertAdjacentElement('afterend', panel)

    button.addEventListener('click', function () {
      panel.hidden = !panel.hidden
      button.setAttribute('aria-expanded', String(!panel.hidden))
      if (!panel.hidden) {
        var name = field(dialog, ['[data-testid=create-name]', '#item-name'])
        if (name && name.value && !textarea.value) textarea.value = name.value
        textarea.focus()
      }
    })

    go.addEventListener('click', async function () {
      var prompt = textarea.value.trim()
      if (!prompt || state.busy) return
      state.busy = true
      go.disabled = true
      status.textContent = T.searching
      sources.textContent = ''
      try {
        var tags = []
        try {
          tags = (await json(await api('GET', '/api/v1/tags'))).map(function (t) { return t.name }).filter(Boolean)
        }
        catch (e) { /* sin etiquetas de contexto */ }
        var res = await api('POST', '/__ai/fill', { prompt: prompt, tags: tags })
        if (!res.ok) {
          status.textContent = res.status === 401 ? T.unauthorized : res.status === 429 ? T.tooMany : T.error
          return
        }
        var r = await res.json()
        setNative(field(dialog, ['[data-testid=create-name]', '#item-name']), r.name)
        setNative(field(dialog, ['#item-desc', 'textarea:not(.bhai-input)']), r.description)
        setNative(dialog.querySelector('#item-mfr'), r.manufacturer)
        setNative(dialog.querySelector('#item-model'), r.modelNumber)
        if (r.price) {
          setNative(dialog.querySelector('#item-price'), r.price.amount)
          setNative(dialog.querySelector('#item-from'), r.price.store)
        }
        fillPhoto(dialog, r.image, r.name)
        var missing = await fillTags(dialog, r.tags || [], tags)
        state.result = r
        status.textContent = T.filled + (r.price ? ' ' + T.price + ': ' + r.price.amount + ' ' + r.price.currency + (r.price.store ? ' (' + r.price.store + ')' : '') : '')
          + (missing.length ? ' ' + T.newTags + ': ' + missing.join(', ') + '.' : '')
        ;(r.sources || []).slice(0, 5).forEach(function (s) {
          var li = document.createElement('li')
          var a = document.createElement('a')
          // Solo enlaces http(s); se abren sin opener ni referer.
          if (/^https?:\/\//i.test(s.uri)) a.href = s.uri
          a.target = '_blank'
          a.rel = 'noopener noreferrer'
          a.referrerPolicy = 'no-referrer'
          a.textContent = s.title || s.uri
          li.appendChild(a)
          sources.appendChild(li)
        })
      }
      catch (e) {
        status.textContent = T.error
      }
      finally {
        state.busy = false
        go.disabled = false
      }
    })

    watchSubmit(dialog, state)
  }

  function scan() {
    var dialogs = document.querySelectorAll('[role=dialog]:not([data-bhai])')
    for (var i = 0; i < dialogs.length; i++) {
      var d = dialogs[i]
      if (d.querySelector('#photo-uploader') && d.querySelector('h2')) enhance(d)
    }
  }

  var pending = false
  new MutationObserver(function () {
    if (pending) return
    pending = true
    requestAnimationFrame(function () {
      pending = false
      scan()
    })
  }).observe(document.documentElement, { childList: true, subtree: true })
  scan()
})()
