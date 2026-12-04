import createClient from "openapi-fetch"
import type { paths } from "../../tipos"
export type Entrada =
  paths["/api/ventas"]["post"]["requestBody"]["content"]["application/json"]
export type Venta = NonNullable<paths["/api/ventas"]["get"]["responses"][200]["content"]["application/json"]>[number]
export function clienteVentas(urlBase: string) {
  return createClient<paths>({ baseUrl: urlBase, credentials: "include" })
}
export async function registrar(urlBase: string, body: Entrada, clave: string) {
  const { data, error } = await clienteVentas(urlBase).POST("/api/ventas", {
    body,
    params: { header: { "Idempotency-Key": clave } },
  })
  if (error || !data)
    throw Error(
      "No se confirmó la venta. Reintenta con los mismos datos o verifica el estado.",
    )
  return data
}
export async function listar(urlBase: string) {
  const { data, error } = await clienteVentas(urlBase).GET("/api/ventas", {
    params: { query: { limite: 100, desplazamiento: 0 } },
  })
  if (error || !data) throw Error("No se pudieron cargar las ventas")
  return data
}
export async function editar(urlBase: string, id: string, body: Entrada, clave: string) {
  const { data, error } = await clienteVentas(urlBase).PUT("/api/ventas/{id}", {
    params: { path: { id }, header: { "Idempotency-Key": clave } },
    body,
  })
  if (error || !data) throw Error("No se pudo actualizar la venta")
  return data
}
