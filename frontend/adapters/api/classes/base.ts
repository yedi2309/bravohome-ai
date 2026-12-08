import type { HttpClient } from '../http-client'

/** Base de las clases cliente: solo comparten el HttpClient. */
export abstract class BaseAPI {
  constructor(protected readonly http: HttpClient) {}
}
