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

export function handlers() {
  const ventas = new Map<string, Venta>()
  const claves = new Map<string, { huella: string; venta: Venta }>()
  const inventario = new Map(productosDemo.map((p) => [p.id, { ...p }]))
  return [
    http.post("*/api/ventas", async ({ request }) => {
      const clave = request.headers.get("Idempotency-Key")
      const body = (await request.json().catch(() => null)) as Solicitud | null
      if (
        !clave ||
        clave.length > 128 ||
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
        return problema(422, "Solicitud inválida")
      }
      const agrupados = new Map<string, number>()
      for (const item of body.productos) {
        const cantidad = (agrupados.get(item.producto_id) ?? 0) + item.cantidad
        if (cantidad > 1000000) return problema(422, "Solicitud inválida")
        agrupados.set(item.producto_id, cantidad)
      }
      const items = [...agrupados].sort(([a], [b]) => a.localeCompare(b))
      const huella = JSON.stringify([body.medio_pago, items])
      const previa = claves.get(clave)
      if (previa)
        return previa.huella === huella
          ? HttpResponse.json(previa.venta, { status: 201 })
          : problema(409, "Clave reutilizada con otros datos")

      const detalles: components["schemas"]["Detalle"][] = []
      for (const [id, cantidad] of items) {
        const producto = inventario.get(id)
        if (!producto) return problema(404, "Producto desconocido")
        if (cantidad > producto.stock) return problema(409, "Stock insuficiente")
        detalles.push({
          producto_id: id,
          nombre: producto.nombre,
          cantidad,
          precio_unitario: producto.precioVenta,
          costo_unitario: producto.costo,
          subtotal: cantidad * producto.precioVenta,
        })
      }
      const total = detalles.reduce((suma, detalle) => suma + detalle.subtotal, 0)
      const venta: Venta = {
        id: crypto.randomUUID(),
        vendedor_id: "22222222-2222-4222-8222-222222222222",
        fecha: new Date().toISOString(),
        medio_pago: body.medio_pago,
        estado: "confirmada",
        total,
        detalles,
      }
      // Validar todas las líneas antes de cambiar el inventario simulado.
      for (const [id, cantidad] of items) {
        const producto = inventario.get(id)!
        producto.stock -= cantidad
      }
      ventas.set(venta.id, venta)
      claves.set(clave, { huella, venta })
      return HttpResponse.json(venta, { status: 201 })
    }),
    http.get("*/api/ventas", ({ request }) => {
      const query = new URL(request.url).searchParams
      const limite = Number(query.get("limite") ?? 50)
      const desde = Number(query.get("desplazamiento") ?? 0)
      if (
        !Number.isInteger(limite) ||
        limite < 1 ||
        limite > 100 ||
        !Number.isInteger(desde) ||
        desde < 0
      ) {
        return problema(422, "Paginación inválida")
      }
      return HttpResponse.json(
        [...ventas.values()].reverse().slice(desde, desde + limite),
      )
    }),
    http.get("*/api/ventas/:id", ({ params }) => {
      const venta = ventas.get(String(params.id))
      return venta ? HttpResponse.json(venta) : problema(404, "Venta desconocida")
    }),
  ]
}
