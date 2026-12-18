import createClient from "openapi-fetch"
import type { paths } from "../../tipos"

export type Entrada =
  paths["/api/ventas"]["post"]["requestBody"]["content"]["application/json"]

export class ErrorRegistroVenta extends Error {
  constructor(
    mensaje: string,
    readonly estadoHTTP: number,
    readonly rechazoDefinitivo: boolean,
  ) {
    super(mensaje)
    this.name = "ErrorRegistroVenta"
  }
}

export function puedeCorregir(error: unknown, esReintento: boolean) {
  return !esReintento && error instanceof ErrorRegistroVenta && error.rechazoDefinitivo
}

export function clienteVentas(urlBase: string) {
  return createClient<paths>({ baseUrl: urlBase, credentials: "include" })
}

export async function registrar(urlBase: string, body: Entrada, clave: string) {
  const { data, error, response } = await clienteVentas(urlBase).POST("/api/ventas", {
    body,
    params: { header: { "Idempotency-Key": clave } },
  })
  if (error || data?.estado !== "confirmada") {
    const estado = response.status
    const stockInsuficiente =
      estado === 409 &&
      [error?.detail, error?.title].some(
        (mensaje) => mensaje?.toLowerCase().trim() === "stock insuficiente",
      )
    if (estado === 404) {
      throw new ErrorRegistroVenta(
        "Producto no encontrado. Revisa los datos.",
        estado,
        true,
      )
    }
    if (estado === 422) {
      throw new ErrorRegistroVenta("Datos inválidos. Revisa la venta.", estado, true)
    }
    if (stockInsuficiente) {
      throw new ErrorRegistroVenta(
        "Stock insuficiente. Ajusta las cantidades.",
        estado,
        true,
      )
    }
    throw new ErrorRegistroVenta(
      "No se confirmó la venta. Reintenta con la misma clave para evitar duplicados.",
      estado,
      false,
    )
  }
  return data
}

export type Venta = Awaited<ReturnType<typeof registrar>>

export async function cambiarVenta(
  urlBase: string,
  venta: Venta,
  productos?: Entrada["productos"],
) {
  const cliente = clienteVentas(urlBase)
  const params = { path: { id: venta.id }, header: { "X-Venta-Version": venta.version } }
  const { response, error } = productos
    ? await cliente.PUT("/api/ventas/{id}", { params, body: { productos } })
    : await cliente.DELETE("/api/ventas/{id}", { params })
  if (!response.ok)
    throw new Error(error?.detail ?? error?.title ?? "No se pudo confirmar el cambio.")
}
