import { createRoot } from "react-dom/client"
import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query"
import { RegistroVenta } from "./componentes/registro-venta/registro-venta"
import type { ProductoSeleccionable } from "./componentes/registro-venta/resumen-venta"
import "./estilos.css"
const cliente = new QueryClient()
function Inventario({
  productos,
}: {
  readonly productos: readonly ProductoSeleccionable[]
}) {
  const consulta = useQuery({
    queryKey: ["inventario-dev"],
    queryFn: () =>
      Promise.all(
        productos.map(async (p) => {
          const r = await fetch("/inventario-dev?producto_id=" + p.id, {
            cache: "no-store",
          })
          if (!r.ok) throw new Error("No se pudo consultar el stock")
          const { cantidad } = await r.json()
          return p.nombre + ": " + cantidad
        }),
      ),
    refetchInterval: 15000,
  })
  return (
    <p className="mx-auto max-w-3xl px-3 text-sm" aria-live="polite">
      Stock disponible ·{" "}
      {consulta.isError ? "Sin conexión" : (consulta.data?.join(" · ") ?? "Consultando…")}
    </p>
  )
}

const usarProductosMSW = import.meta.env.DEV && import.meta.env.VITE_MSW !== "false"
const usarProductosDemo = import.meta.env.VITE_PRODUCTOS_DEMO === "true"
let productosDemo: readonly ProductoSeleccionable[] | undefined
if (usarProductosMSW) {
  const { worker } = await import("./mocks/browser")
  await worker.start({ onUnhandledRequest: "bypass" })
  productosDemo = (await import("./mocks/productos-demo")).productosDemo
} else if (usarProductosDemo) {
  // Solo la imagen de desarrollo local habilita estos datos.
  // Las ventas se envian al backend, no a MSW.
  productosDemo = (await import("./mocks/productos-demo")).productosDemo
}

function Aplicacion() {
  const consulta = useQuery({
    queryKey: ["catalogo-productos"],
    enabled: !usarProductosMSW && !usarProductosDemo,
    queryFn: async (): Promise<readonly ProductoSeleccionable[]> => {
      const respuesta = await fetch("/api/catalogo/productos", {
        credentials: "include",
        cache: "no-store",
      })
      if (!respuesta.ok) throw new Error("No se pudo cargar el catálogo de Productos")
      const cuerpo = (await respuesta.json()) as {
        id: string
        nombre: string
        sku: string
        precio_venta: number
      }[]
      if (!Array.isArray(cuerpo)) throw new Error("Respuesta de catálogo inválida")
      return cuerpo.map((p) => ({
        id: p.id,
        nombre: p.nombre,
        sku: p.sku,
        precioVenta: p.precio_venta,
      }))
    },
    refetchInterval: 10_000,
  })
  const productos = productosDemo ?? consulta.data ?? []

  return (
    <>
      {!usarProductosMSW && !usarProductosDemo && consulta.isLoading && (
        <p className="mx-auto max-w-3xl px-6 pt-4" role="status">
          Cargando productos…
        </p>
      )}
      {!usarProductosMSW && !usarProductosDemo && consulta.isError && (
        <div className="mx-auto flex max-w-3xl items-center gap-3 px-6 pt-4" role="alert">
          <p>No se pudo cargar el catálogo. Comprueba la conexión con Productos.</p>
          <button type="button" onClick={() => void consulta.refetch()}>
            Reintentar
          </button>
        </div>
      )}
      {!usarProductosMSW &&
        !usarProductosDemo &&
        consulta.isSuccess &&
        productos.length === 0 && (
          <p className="mx-auto max-w-3xl px-6 pt-4" role="status">
            No hay productos habilitados para la venta en Productos.
          </p>
        )}
      {import.meta.env.VITE_PRODUCTOS_DEMO === "true" && (
        <output className="block mx-auto max-w-3xl p-3 text-sm">
          Entorno de demostración: productos y precios simulados; ventas en el backend
          local.
        </output>
      )}
      {import.meta.env.PROD && productosDemo && <Inventario productos={productosDemo} />}
      <RegistroVenta urlBase="" puedeOperar productos={productos} />
    </>
  )
}

createRoot(document.getElementById("root")!).render(
  <QueryClientProvider client={cliente}>
    <Aplicacion />
  </QueryClientProvider>,
)
