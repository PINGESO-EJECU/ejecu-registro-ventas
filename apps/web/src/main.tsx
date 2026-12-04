import { createRoot } from "react-dom/client"
import { QueryClient, QueryClientProvider, useQuery } from "@tanstack/react-query"
import { RegistroVenta } from "./componentes/registro-venta/registro-venta"
import type { ProductoSeleccionable } from "./componentes/registro-venta/resumen-venta"
import "./estilos.css"
const cliente = new QueryClient()
function Inventario({ productos }: { productos: readonly ProductoSeleccionable[] }) {
  const consulta = useQuery({
    queryKey: ["inventario-dev"],
    queryFn: () =>
      Promise.all(
        productos.map(async (p) => {
          const r = await fetch("/inventario-dev?producto_id=" + p.id, { cache: "no-store" })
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

async function iniciar() {
  let productos: readonly ProductoSeleccionable[] | undefined
  if (import.meta.env.DEV && import.meta.env.VITE_MSW !== "false") {
    const { worker } = await import("./mocks/browser")
    await worker.start({ onUnhandledRequest: "bypass" })
    productos = (await import("./mocks/productos-demo")).productosDemo
  } else if (import.meta.env.VITE_PRODUCTOS_DEMO === "true") {
    // Solo la imagen de desarrollo local habilita estos datos.
    // Las ventas se envian al backend, no a MSW.
    productos = (await import("./mocks/productos-demo")).productosDemo
  }
  createRoot(document.getElementById("root")!).render(
    <QueryClientProvider client={cliente}>
      {import.meta.env.VITE_PRODUCTOS_DEMO === "true" && (
        <p className="mx-auto max-w-3xl p-3 text-sm" role="status">
          Entorno de demostración: productos y precios simulados; ventas en el backend local.
        </p>
      )}
      {import.meta.env.PROD && productos && <Inventario productos={productos} />}
      <RegistroVenta urlBase="" puedeOperar productos={productos} />
    </QueryClientProvider>,
  )
}
void iniciar()
