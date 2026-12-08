import { readFileSync } from 'node:fs'
import { expect, type Page } from '@playwright/test'
import { USERS_FILE } from '../global-setup'

export interface TestUser { email: string, password: string, name: string }

export function users(): { owner: TestUser, member: TestUser } {
  return JSON.parse(readFileSync(USERS_FILE, 'utf8'))
}

const PREFS_KEY = 'bravohome/preferences/location'

/** Inicia sesión por la interfaz (el camino real del usuario). */
export async function loginUI(page: Page, u: TestUser, expectPath = /\/home$/): Promise<void> {
  await page.getByLabel('Correo electrónico').fill(u.email)
  await page.getByLabel('Contraseña', { exact: true }).fill(u.password)
  await page.getByTestId('auth-submit').click()
  await expect(page).toHaveURL(expectPath)
}

/** Sesión por API: comparte cookies con la página (`page.request`). */
export async function loginAPI(page: Page, u: TestUser): Promise<void> {
  const res = await page.request.post('/api/v1/users/login', { data: { username: u.email, password: u.password, stayLoggedIn: true } })
  expect(res.ok(), await res.text()).toBeTruthy()
}

/** Crea una colección nueva (con sus datos base) y la deja activa. */
export async function freshCollection(page: Page, name = `E2E ${Date.now().toString(36)}`): Promise<{ id: string, name: string }> {
  const res = await page.request.post('/api/v1/groups', { data: { name, currency: 'EUR' } })
  expect(res.status(), await res.text()).toBe(201)
  const g = await res.json() as { id: string, name: string }
  await useCollection(page, g.id)
  return g
}

/** Fija la colección activa en las preferencias (local y servidor). */
export async function useCollection(page: Page, id: string): Promise<void> {
  const current = await (await page.request.get('/api/v1/users/self/settings')).json().catch(() => ({})) as Record<string, unknown>
  await page.request.put('/api/v1/users/self/settings', { data: { ...current, collectionId: id } })
  await page.goto('/forgot-password')
  await page.evaluate(([key, gid]) => {
    const prefs = JSON.parse(localStorage.getItem(key!) ?? '{}')
    localStorage.setItem(key!, JSON.stringify({ ...prefs, collectionId: gid }))
    localStorage.removeItem(`${key}:base`)
  }, [PREFS_KEY, id])
}

async function itemTypeId(page: Page, gid: string): Promise<string> {
  const types = await (await page.request.get('/api/v1/entity-types', { headers: { 'X-Tenant': gid } })).json() as { id: string, isLocation: boolean }[]
  return types.find(t => !t.isLocation)!.id
}

export async function createItem(page: Page, gid: string, name: string, extra: Record<string, unknown> = {}): Promise<{ id: string }> {
  const entityTypeId = await itemTypeId(page, gid)
  const res = await page.request.post('/api/v1/entities', { data: { name, quantity: 1, entityTypeId, ...extra }, headers: { 'X-Tenant': gid } })
  expect(res.status(), await res.text()).toBe(201)
  return res.json() as Promise<{ id: string }>
}

export async function countItems(page: Page, gid: string): Promise<number> {
  const res = await page.request.get('/api/v1/entities?isLocation=false&pageSize=1', { headers: { 'X-Tenant': gid } })
  return ((await res.json()) as { total: number }).total
}
