import { createRoot } from "react-dom/client"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { RegistroVenta } from "./componentes/registro-venta/registro-venta"
import type { ProductoSeleccionable } from "./componentes/registro-venta/resumen-venta"
import "./estilos.css"
const cliente = new QueryClient()
async function iniciar() {
  let productos: readonly ProductoSeleccionable[] | undefined
  if (import.meta.env.DEV && import.meta.env.VITE_MSW !== "false") {
    const { worker } = await import("./mocks/browser")
    await worker.start({ onUnhandledRequest: "bypass" })
    productos = (await import("./mocks/productos-demo")).productosDemo
  } else if (import.meta.env.VITE_PRODUCTOS_DEMO === "true") {
    // Solo la imagen de desarrollo individual habilita estos datos.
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
      <RegistroVenta urlBase="" puedeOperar productos={productos} />
    </QueryClientProvider>,
  )
}
void iniciar()
