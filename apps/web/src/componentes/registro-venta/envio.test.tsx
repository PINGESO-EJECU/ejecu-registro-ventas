import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { renderToStaticMarkup } from "react-dom/server"
import { setupServer } from "msw/node"
import { afterAll, beforeAll, expect, it, vi } from "vitest"
import { handlers, productoDemo } from "../../mocks/handlers"
import { useRegistroVenta } from "./use-registro-venta"
import { clienteVentas, type Entrada } from "./registro-venta.api"

const base = "http://ventas.test"
const servidor = setupServer()
beforeAll(() => servidor.listen({ onUnhandledRequest: "error" }))
afterAll(() => servidor.close())

function prepararEnvio() {
  servidor.resetHandlers(...handlers())
  const cache = new QueryClient()
  cache.setQueryData(["ventas", base, 0], [])
  cache.setQueryData(["inventario-dev"], [10])
  let registro!: ReturnType<typeof useRegistroVenta>
  function Formulario() {
    registro = useRegistroVenta(base)
    return null
  }
  renderToStaticMarkup(
    <QueryClientProvider client={cache}>
      <Formulario />
    </QueryClientProvider>,
  )
  return { registro, cache }
}

it("ignora el doble envío, copia las cantidades e invalida ventas e inventario al confirmar", async () => {
  const { registro, cache } = prepararEnvio()
  const linea = { producto_id: productoDemo, cantidad: 2 }
  const entrada: Entrada = { medio_pago: "debito", productos: [linea] }
  registro.reintentar()
  expect(cache.getMutationCache().getAll()).toHaveLength(0)
  registro.enviar(entrada)
  linea.cantidad = 5
  registro.enviar(entrada)
  await vi.waitFor(() =>
    expect(cache.getMutationCache().getAll()[0]?.state.status).toBe("success"),
  )
  expect(cache.getMutationCache().getAll()).toHaveLength(1)
  const { data } = await clienteVentas(base).GET("/api/ventas")
  expect(data?.items).toHaveLength(1)
  expect(data?.items?.[0]?.total).toBe(3000)
  expect(cache.getQueryState(["ventas", base, 0])?.isInvalidated).toBe(true)
  expect(cache.getQueryState(["inventario-dev"])?.isInvalidated).toBe(true)
})

it("un rechazo actualiza inventario sin anunciar una venta confirmada", async () => {
  const { registro, cache } = prepararEnvio()
  registro.enviar({
    medio_pago: "debito",
    productos: [{ producto_id: productoDemo, cantidad: 11 }],
  })
  await vi.waitFor(() =>
    expect(cache.getMutationCache().getAll()[0]?.state.status).toBe("error"),
  )
  expect(cache.getQueryState(["inventario-dev"])?.isInvalidated).toBe(true)
  expect(cache.getQueryState(["ventas", base, 0])?.isInvalidated).toBe(false)
})
