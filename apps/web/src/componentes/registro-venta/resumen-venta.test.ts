import { describe, expect, it } from "vitest"
import { resumirVenta, type ProductoSeleccionable } from "./resumen-venta"

const productos: ProductoSeleccionable[] = [
  { id: "a", nombre: "Cuaderno", precioVenta: 1500 },
  { id: "b", nombre: "Lápiz", precioVenta: 500 },
  { id: "c", nombre: "Sin precio" },
  { id: "d", nombre: "Gratis", precioVenta: 0 },
]
const item = (producto_id: string, cantidad: number) => ({ producto_id, cantidad })

describe("resumen de venta orientativo", () => {
  it("suma cantidades y subtotales de distintos productos", () => {
    expect(resumirVenta([item("a", 2), item("b", 3)], productos)).toEqual({
      total: 4500,
      unidades: 5,
    })
  })
  it("admite un precio cero explícito", () => {
    expect(resumirVenta([item("d", 2)], productos)).toEqual({ total: 0, unidades: 2 })
  })
  it("agrupa cantidades repetidas sin alterar el total", () => {
    expect(resumirVenta([item("a", 1), item("a", 2)], productos)).toEqual({
      total: 4500,
      unidades: 3,
    })
  })
  it.each([
    { items: [] },
    { items: [item("", 1)] },
    { items: [item("x", 1)] },
    { items: [item("c", 1)] },
  ])("no inventa un total cuando faltan datos ($items)", ({ items }) => {
    expect(resumirVenta(items, productos)).toBeNull()
  })
  it.each([0, -1, 1.5, NaN, Infinity, 1000001])(
    "rechaza cantidades inválidas (%s)",
    (cantidad) => expect(resumirVenta([item("a", cantidad)], productos)).toBeNull(),
  )
  it("rechaza el exceso de cantidad acumulada por producto", () => {
    expect(resumirVenta([item("a", 1000000), item("a", 1)], productos)).toBeNull()
  })
  it("rechaza importes fuera de la precisión segura de JavaScript", () => {
    const caros = [{ id: "a", nombre: "Caro", precioVenta: Number.MAX_SAFE_INTEGER }]
    expect(resumirVenta([item("a", 2)], caros)).toBeNull()
  })
})
