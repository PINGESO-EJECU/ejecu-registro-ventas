import type { Entrada } from "./registro-venta.api"

// La aplicación que compone el microcomponente entrega estas opciones.
// El precio es orientativo; el backend siempre obtiene el importe definitivo.
export type ProductoSeleccionable = {
  id: string
  nombre: string
  sku?: string
  precioVenta?: number
}

export function precioValido(precio: number | undefined): precio is number {
  return precio !== undefined && Number.isSafeInteger(precio) && precio >= 0
}

export function resumirVenta(
  items: Entrada["productos"],
  productos: readonly ProductoSeleccionable[],
) {
  if (!items || items.length === 0 || items.length > 100) return null
  const opciones = new Map(productos.map((producto) => [producto.id, producto]))
  const cantidades = new Map<string, number>()
  let total = 0
  for (const item of items) {
    const precio = opciones.get(item.producto_id)?.precioVenta
    if (!precioValido(precio) || !Number.isInteger(item.cantidad) || item.cantidad < 1) {
      return null
    }
    const cantidad = (cantidades.get(item.producto_id) ?? 0) + item.cantidad
    if (cantidad > 1000000) return null
    cantidades.set(item.producto_id, cantidad)
    const subtotal = precio * item.cantidad
    if (!Number.isSafeInteger(subtotal) || !Number.isSafeInteger(total + subtotal)) {
      return null
    }
    total += subtotal
  }
  return { total, unidades: [...cantidades.values()].reduce((a, b) => a + b, 0) }
}

export const formatoPesos = new Intl.NumberFormat("es-CL", {
  style: "currency",
  currency: "CLP",
  maximumFractionDigits: 0,
})
