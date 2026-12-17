import type { ProductoSeleccionable } from "../componentes/registro-venta/resumen-venta"

// Exclusivamente para la aplicación de desarrollo con MSW.
export const productoDemo = "33333333-3333-4333-8333-333333333333"
export const productosDemo = [
  {
    id: productoDemo,
    nombre: "Cuaderno de prueba",
    precioVenta: 1500,
    costo: 900,
    stock: 10,
  },
  {
    id: "44444444-4444-4444-8444-444444444444",
    nombre: "Lápiz de prueba",
    precioVenta: 500,
    costo: 300,
    stock: 10,
  },
] satisfies (ProductoSeleccionable & { costo: number; stock: number })[]
