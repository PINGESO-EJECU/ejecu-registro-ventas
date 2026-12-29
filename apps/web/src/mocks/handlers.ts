import { http, HttpResponse } from "msw"
import type { components } from "../tipos"
import { productosDemo } from "./productos-demo"
export { productoDemo } from "./productos-demo"

type Venta = components["schemas"]["Venta"]
type Solicitud = components["schemas"]["Solicitud"]

function problema(status: number, title: string) {
  return HttpResponse.json(
    { status, title },
    {
      status,
      headers: { "Content-Type": "application/problem+json" },
    },
  )
}

function agrupar(body: Solicitud | null, clave: string | null, actual?: Venta) {
  if (
    (!actual && (!clave || clave.length > 128)) ||
    !body ||
    !["efectivo", "debito", "credito", "transferencia"].includes(body.medio_pago) ||
    !Array.isArray(body.productos) ||
    !body.productos.length ||
    body.productos.length > 100 ||
    body.productos.some(
      (p) =>
        !p || !Number.isInteger(p.cantidad) || p.cantidad < 1 || p.cantidad > 1000000,
    )
  ) {
    return null
  }
  const agrupados = new Map<string, number>()
  for (const item of body.productos) {
    const cantidad = (agrupados.get(item.producto_id) ?? 0) + item.cantidad
    if (cantidad > 1000000) return null
    agrupados.set(item.producto_id, cantidad)
  }
  return [...agrupados].sort(([a], [b]) => a.localeCompare(b))
}
export function handlers() {
  const ventas = new Map<string, Venta>()
  const claves = new Map<string, { huella: string; venta: Venta }>()
  const inventario = new Map(productosDemo.map((p) => [p.id, { ...p }]))
  function calcularDetalles(items: [string, number][], actual?: Venta) {
    const detalles: components["schemas"]["Detalle"][] = []
    for (const [id, cantidad] of items) {
      const producto = inventario.get(id)
      if (!producto) return problema(404, "Producto desconocido")
      const anterior = actual?.detalles?.find((d) => d.producto_id === id)?.cantidad ?? 0
      if (cantidad - anterior > producto.stock) return problema(409, "Stock insuficiente")
      detalles.push({
        producto_id: id,
        nombre: producto.nombre,
        cantidad,
        precio_unitario: producto.precioVenta,
        costo_unitario: producto.costo,
        subtotal: cantidad * producto.precioVenta,
      })
    }
    return detalles
  }
  function respuestaPrevia(clave: string, huella: string) {
    const previa = claves.get(clave)
    if (previa && !ventas.has(previa.venta.id)) return problema(409, "Venta eliminada")
    if (previa)
      return previa.huella === huella
        ? HttpResponse.json(previa.venta, { status: 201 })
        : problema(409, "Clave reutilizada con otros datos")
  }
  const guardar = async (request: Request, id?: string) => {
    const clave = request.headers.get("Idempotency-Key")
    const body = (await request.json().catch(() => null)) as Solicitud | null
    const actual = id ? ventas.get(id) : undefined
    if (id && !actual) return problema(404, "Venta desconocida")
    if (actual && request.headers.get("X-Venta-Version") !== actual.version)
      return problema(409, "Actualiza el listado")
    if (body && actual) body.medio_pago = actual.medio_pago as Solicitud["medio_pago"]
    const items = agrupar(body, clave, actual)
    if (!body || !items) return problema(422, "Solicitud inválida")
    const huella = JSON.stringify([body.medio_pago, items])
    const previa = actual ? undefined : respuestaPrevia(clave!, huella)
    if (previa) return previa
    const detalles = calcularDetalles(items, actual)
    if (!Array.isArray(detalles)) return detalles
    const total = detalles.reduce((suma, detalle) => suma + detalle.subtotal, 0)
    for (const d of actual?.detalles ?? [])
      inventario.get(d.producto_id)!.stock += d.cantidad
    for (const [id, cantidad] of items) inventario.get(id)!.stock -= cantidad
    if (actual) {
      Object.assign(actual, { detalles, total, version: crypto.randomUUID() })
      return HttpResponse.json(actual)
    }
    const venta: Venta = {
      version: crypto.randomUUID(),
      id: crypto.randomUUID(),
      vendedor_id: "22222222-2222-4222-8222-222222222222",
      fecha: new Date().toISOString(),
      medio_pago: body.medio_pago,
      estado: "confirmada",
      total,
      detalles,
    }
    ventas.set(venta.id, venta)
    claves.set(clave!, { huella, venta })
    return HttpResponse.json(venta, { status: 201 })
  }
  return [
    http.post("*/api/ventas", ({ request }) => guardar(request)),
    http.put("*/api/ventas/:id", ({ request, params }) =>
      guardar(request, String(params.id)),
    ),
    http.delete("*/api/ventas/:id", ({ request, params }) => {
      const venta = ventas.get(String(params.id))
      if (!venta) return problema(404, "Venta desconocida")
      if (venta.version !== request.headers.get("X-Venta-Version"))
        return problema(409, "Actualiza el listado")
      for (const d of venta.detalles ?? [])
        inventario.get(d.producto_id)!.stock += d.cantidad
      ventas.delete(venta.id)
      return new HttpResponse(null, { status: 204 })
    }),
    http.get("*/api/ventas/productos/:id", ({ params }) => {
      const p = inventario.get(String(params.id))
      return p
        ? HttpResponse.json({ nombre: p.nombre, precio_venta: p.precioVenta })
        : problema(404, "Producto desconocido")
    }),
    http.get("*/api/ventas", ({ request }) => {
      const query = new URL(request.url).searchParams
      const pagina = Number(query.get("pagina") ?? 1)
      const tamano = Number(query.get("tamano") ?? 50)
      if (
        !Number.isInteger(pagina) ||
        pagina < 1 ||
        !Number.isInteger(tamano) ||
        tamano < 1 ||
        tamano > 100
      ) {
        return problema(422, "Paginación inválida")
      }
      const todas = [...ventas.values()].reverse()
      const inicio = (pagina - 1) * tamano
      const items: components["schemas"]["VentaListado"][] = todas
        .slice(inicio, inicio + tamano)
        .map((v) => ({
          id: v.id,
          vendedor_id: v.vendedor_id,
          fecha: v.fecha,
          medio_pago: v.medio_pago,
          estado: v.estado === "confirmada" ? "emitida" : v.estado,
          total: v.total,
          detalle: (v.detalles ?? []).map((d) => ({
            producto_id: d.producto_id,
            sku: d.sku ?? "",
            nombre: d.nombre,
            cantidad: d.cantidad,
            precio_unitario: d.precio_unitario,
            subtotal: d.subtotal,
          })),
        }))
      return HttpResponse.json({
        items,
        pagina,
        tamano,
        total: todas.length,
      })
    }),
    http.get("*/api/ventas/:id", ({ params }) => {
      const venta = ventas.get(String(params.id))
      return venta ? HttpResponse.json(venta) : problema(404, "Venta desconocida")
    }),
  ]
}
