import { mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'
import { request, type FullConfig } from '@playwright/test'

/**
 * Registra una sola vez el propietario y el miembro que usan los tests (el
 * registro está limitado a 5 por minuto e IP). Cada test crea después su
 * propia colección, así los tests no comparten datos.
 */
export const USERS_FILE = join(dirname(fileURLToPath(import.meta.url)), '.auth', 'users.json')

export default async function globalSetup(config: FullConfig): Promise<void> {
  const baseURL = config.projects[0]!.use.baseURL!
  const ctx = await request.newContext({ baseURL })
  const id = `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`
  const users = {
    owner: { email: `e2e-owner-${id}@example.com`, password: `Correct-Horse-${id}-Owner`, name: 'E2E Owner' },
    member: { email: `e2e-member-${id}@example.com`, password: `Correct-Horse-${id}-Member`, name: 'E2E Member' },
  }
  for (const u of Object.values(users)) {
    const res = await ctx.post('/api/v1/users/register', { data: u })
    if (res.status() !== 204) throw new Error(`register ${u.email}: ${res.status()} ${await res.text()}`)
  }
  await ctx.dispose()
  mkdirSync(dirname(USERS_FILE), { recursive: true })
  writeFileSync(USERS_FILE, JSON.stringify(users))
}
