<script setup lang="ts">
import { ArrowLeft, MapPin, Package, ScanLine } from 'lucide-vue-next'
import { onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { NuxtLink } from '#components'
import { definePageMeta, navigateTo } from '#imports'
import { useUserApi } from '../../adapters/composables/use-user-api'
import { createQrDetector, type QrDetector } from '../../adapters/composables/use-qr-detector'
import { AR_FRAME_MS, ArTracker, TtlCache, type Detection } from '../../domain/ar-tracker'
import type { Quad } from '../../domain/homography'
import { classifyScan, entityPath } from '../../domain/scan'

/**
 * Escáner AR (sección 5.4.4, estados 2): cámara trasera 1080p, detección QR
 * en un Web Worker a ~20 fps, caché de entidades de 60 s, suavizado LERP 0,6
 * y homografía de 4 puntos aplicada con `matrix3d` para proyectar la ficha
 * bajo cada código (máx. 10, expulsión a 1,5 s). Se pausa al ocultar la
 * pestaña.
 */
definePageMeta({ layout: 'empty', middleware: 'auth' })

interface Card { value: string, transform: string | null, entity: { id: string, name: string, isLocation: boolean, assetId: string } | null }

const CARD_W = 240
const CARD_H = 88
const { t } = useI18n()
const api = useUserApi()
const video = ref<HTMLVideoElement | null>(null)
const stage = ref<HTMLDivElement | null>(null)
const cards = shallowRef<Card[]>([])
const state = ref<'idle' | 'starting' | 'active' | 'paused' | 'error'>('idle')
const tracker = new ArTracker(CARD_W, CARD_H)
const cache = new TtlCache<Card['entity'] | 'pending'>()
let stream: MediaStream | null = null
let detector: QrDetector | null = null
let timer: ReturnType<typeof setTimeout> | null = null

async function start() {
  state.value = 'starting'
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      audio: false, video: { facingMode: { ideal: 'environment' }, width: { ideal: 1920 }, height: { ideal: 1080 } },
    })
    video.value!.srcObject = stream
    await video.value!.play()
    detector ??= createQrDetector()
    state.value = 'active'
    loop()
  }
  catch {
    state.value = 'error'
  }
}

function stop() {
  if (timer) clearTimeout(timer)
  timer = null
  stream?.getTracks().forEach(tr => tr.stop())
  stream = null
}

/** Coordenadas del vídeo (intrínsecas) a la pantalla con object-cover. */
function toScreen(corners: { x: number, y: number }[]): Quad {
  const v = video.value!
  const W = stage.value!.clientWidth
  const H = stage.value!.clientHeight
  const s = Math.max(W / v.videoWidth, H / v.videoHeight)
  const ox = (W - v.videoWidth * s) / 2
  const oy = (H - v.videoHeight * s) / 2
  return corners.map(p => ({ x: p.x * s + ox, y: p.y * s + oy })) as unknown as Quad
}

function resolve(value: string): Card['entity'] {
  const now = performance.now()
  const hit = cache.get(value, now)
  if (hit !== undefined) return hit === 'pending' ? null : hit
  const r = classifyScan(value, location.origin)
  if (r.kind !== 'route') {
    cache.set(value, null, now)
    return null
  }
  cache.set(value, 'pending', now)
  const load = r.entity.type === 'asset'
    ? api.assets.get(r.entity.id).then(res => res.items[0] ?? null)
    : api.items.get(r.entity.id)
  void load.then((e) => {
    cache.set(value, e ? { id: e.id, name: e.name, isLocation: e.isLocation, assetId: e.assetId } : null, performance.now())
  }).catch(() => cache.set(value, null, performance.now()))
  return null
}

async function loop() {
  if (state.value !== 'active' || !video.value || !detector) return
  const started = performance.now()
  try {
    if (video.value.readyState >= 2) {
      const bitmap = await createImageBitmap(video.value)
      const codes = await detector.detect(bitmap)
      if (codes) {
        const detections: Detection[] = codes.map(c => ({ value: c.value, corners: toScreen(c.corners) }))
        const live = tracker.update(detections, performance.now())
        cards.value = live.map(c => ({ value: c.value, transform: c.transform, entity: resolve(c.value) }))
      }
    }
  }
  catch {
    // Fotograma perdido: se sigue con el siguiente.
  }
  timer = setTimeout(loop, Math.max(0, AR_FRAME_MS - (performance.now() - started)))
}

function onVisibility() {
  if (document.visibilityState === 'hidden' && state.value === 'active') {
    state.value = 'paused'
    stop()
  }
  else if (document.visibilityState === 'visible' && state.value === 'paused') {
    void start()
  }
}

onMounted(() => {
  document.addEventListener('visibilitychange', onVisibility)
  void start()
})
onBeforeUnmount(() => {
  document.removeEventListener('visibilitychange', onVisibility)
  stop()
  detector?.terminate()
  tracker.clear()
})
</script>

<template>
  <div ref="stage" class="fixed inset-0 overflow-hidden bg-black text-white">
    <video ref="video" class="absolute inset-0 size-full object-cover" muted playsinline />
    <div class="pointer-events-none absolute inset-0" aria-live="polite">
      <button
        v-for="c in cards"
        :key="c.value"
        type="button"
        class="liquid-glass-surface pointer-events-auto absolute left-0 top-0 flex items-center gap-3 !rounded-3xl px-4 text-left text-foreground"
        :style="{ width: `${CARD_W}px`, height: `${CARD_H}px`, transform: c.transform ?? 'none', transformOrigin: '0 0', visibility: c.transform ? 'visible' : 'hidden' }"
        :disabled="!c.entity"
        @click="c.entity && navigateTo(entityPath(c.entity))"
      >
        <span class="glass-icon size-10 shrink-0">
          <MapPin v-if="c.entity?.isLocation" class="size-5" aria-hidden="true" />
          <Package v-else class="size-5" aria-hidden="true" />
        </span>
        <span class="min-w-0">
          <span class="block truncate font-semibold">{{ c.entity?.name ?? t('ar.resolving') }}</span>
          <span v-if="c.entity?.assetId" class="vibrancy font-mono text-xs">#{{ c.entity.assetId }}</span>
        </span>
      </button>
    </div>
    <header class="absolute inset-x-3 top-[max(0.75rem,env(safe-area-inset-top))] flex items-center gap-2">
      <NuxtLink to="/home" class="glass liquid-glass-pill grid size-11 place-items-center text-foreground" :aria-label="t('common.back')">
        <ArrowLeft class="size-5" aria-hidden="true" />
      </NuxtLink>
      <div class="glass flex h-11 flex-1 items-center gap-2 rounded-full px-4 text-sm text-foreground">
        <ScanLine class="size-4" aria-hidden="true" />
        <span class="truncate">{{ state === 'error' ? t('scanner.errors.denied') : t('ar.help', { count: cards.length }) }}</span>
      </div>
    </header>
  </div>
</template>
