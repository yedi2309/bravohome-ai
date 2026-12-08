import { defineNuxtRouteMiddleware, navigateTo, useState } from '#imports'
import { useSession } from '../../adapters/composables/use-session'
import { useServerEvents } from '../../adapters/composables/use-server-events'
import { useCollections } from '../../application/composables/use-collections'

/**
 * Middleware `auth` (sección 5.2): exige la cookie `bh.auth.session`,
 * guarda la ruta de retorno en `useState("authRedirect")`, hidrata
 * `user.self()` y fija una colección activa. Sin sesión válida vuelve a `/`;
 * sin colecciones, a `/no-collections`.
 */
export default defineNuxtRouteMiddleware(async (to) => {
  const session = useSession()
  const redirect = useState<string | null>('authRedirect', () => null)
  if (!session.hasSessionCookie()) {
    redirect.value = to.fullPath
    return navigateTo('/')
  }
  let defaultGroupId: string | null
  try {
    defaultGroupId = (await session.ensureUser()).defaultGroupId
  }
  catch {
    session.forget()
    redirect.value = to.fullPath
    return navigateTo('/')
  }
  const collections = useCollections()
  let active: string | null
  try {
    active = await collections.ensure(defaultGroupId)
  }
  catch {
    return
  }
  if (active === null) {
    if (to.path !== '/no-collections') return navigateTo('/no-collections')
    return
  }
  useServerEvents().connect(active)
})
