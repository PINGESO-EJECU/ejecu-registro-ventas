import { afterAll, afterEach, beforeAll, expect, it } from "vitest"
import { http, HttpResponse } from "msw"
import { setupServer } from "msw/node"
import { handlers, productoDemo } from "../../mocks/handlers"
import {
  cambiarVenta,
  clienteVentas,
  ErrorRegistroVenta,
  puedeCorregir,
  registrar,
  type Entrada,
} from "./registro-venta.api"

const servidor = setupServer()
const base = "http://ventas.test"
const entrada: Entrada = {
  medio_pago: "debito",
  productos: [{ producto_id: productoDemo, cantidad: 2 }],
}
beforeAll(() => servidor.listen({ onUnhandledRequest: "error" }))
afterEach(() => servidor.resetHandlers())
afterAll(() => servidor.close())

it("registra, reintenta y consulta la misma venta", async () => {
  servidor.use(...handlers())
  const venta = await registrar(base, entrada, "compra")
  expect(venta.total).toBe(3000)
  expect((await registrar(base, entrada, "compra")).id).toBe(venta.id)
  const cliente = clienteVentas(base)
  const listado = (await cliente.GET("/api/ventas")).data
  expect(listado?.total).toBe(1)
  expect(listado?.items?.[0]?.id).toBe(venta.id)
  expect(
    (await cliente.GET("/api/ventas/{id}", { params: { path: { id: venta.id } } })).data,
  ).toEqual(venta)
  await expect(
    registrar(base, { ...entrada, medio_pago: "credito" }, "compra"),
  ).rejects.toThrow()
})

it("informa el error cuando el producto no existe", async () => {
  servidor.use(...handlers())
  await expect(
    registrar(
      base,
      { ...entrada, productos: [{ producto_id: crypto.randomUUID(), cantidad: 1 }] },
      "compra",
    ),
  ).rejects.toThrow()
})

it.each([404, 422, 409])(
  "permite corregir un rechazo inicial HTTP %i",
  async (estado) => {
    servidor.use(
      http.post(`${base}/api/ventas`, () =>
        HttpResponse.json(
          {
            title: estado === 409 ? "Stock insuficiente" : "Solicitud rechazada",
            status: estado,
          },
          { status: estado },
        ),
      ),
    )
    const error = await registrar(base, entrada, "rechazo").catch((e: unknown) => e)
    expect(error).toBeInstanceOf(ErrorRegistroVenta)
    expect(puedeCorregir(error, false)).toBe(true)
    expect(puedeCorregir(error, true)).toBe(false)
  },
)

it.each([409, 500, 503])(
  "conserva la clave ante un resultado incierto HTTP %i",
  async (estado) => {
    servidor.use(
      http.post(`${base}/api/ventas`, () =>
        HttpResponse.json({ title: "Error", status: estado }, { status: estado }),
      ),
    )
    const error = await registrar(base, entrada, "incierto").catch((e: unknown) => e)
    expect(error).toBeInstanceOf(ErrorRegistroVenta)
    expect(puedeCorregir(error, false)).toBe(false)
  },
)

it("conserva la clave ante un error de red", async () => {
  servidor.use(http.post(`${base}/api/ventas`, () => HttpResponse.error()))
  const error = await registrar(base, entrada, "red").catch((e: unknown) => e)
  expect(error).toBeInstanceOf(Error)
  expect(puedeCorregir(error, false)).toBe(false)
})

it("registra dos productos con sus propios precios y conserva el reintento", async () => {
  servidor.use(...handlers())
  const lapiz = "44444444-4444-4444-8444-444444444444"
  const productos = [
    { producto_id: productoDemo, cantidad: 2 },
    { producto_id: lapiz, cantidad: 3 },
  ]
  const venta = await registrar(base, { ...entrada, productos }, "varios")
  expect(venta.total).toBe(4500)
  expect(venta.detalles).toHaveLength(2)
  expect(
    (await registrar(base, { ...entrada, productos: [...productos].reverse() }, "varios"))
      .id,
  ).toBe(venta.id)
  await expect(
    registrar(
      base,
      { ...entrada, productos: [{ producto_id: lapiz, cantidad: 8 }] },
      "exceso",
    ),
  ).rejects.toThrow("Stock insuficiente")
  expect(
    (
      await registrar(
        base,
        { ...entrada, productos: [{ producto_id: lapiz, cantidad: 7 }] },
        "resto",
      )
    ).total,
  ).toBe(3500)
})

it("no consume stock de la primera línea si otra línea se rechaza", async () => {
  servidor.use(...handlers())
  await expect(
    registrar(
      base,
      {
        ...entrada,
        productos: [
          { producto_id: productoDemo, cantidad: 2 },
          { producto_id: "44444444-4444-4444-8444-444444444444", cantidad: 11 },
        ],
      },
      "rechazada",
    ),
  ).rejects.toThrow("Stock insuficiente")
  const venta = await registrar(
    base,
    {
      ...entrada,
      productos: [{ producto_id: productoDemo, cantidad: 10 }],
    },
    "posterior",
  )
  expect(venta.total).toBe(15000)
})

it("edita cantidades, rechaza cambios obsoletos y elimina la venta", async () => {
  servidor.use(...handlers())
  const venta = await registrar(base, entrada, "original")
  const listar = async () => (await clienteVentas(base).GET("/api/ventas")).data?.items ?? []
  await cambiarVenta(base, venta, [{ producto_id: productoDemo, cantidad: 3 }])
  const [editadaResumen] = await listar()
  expect(editadaResumen.total).toBe(4500)
  const editada = (
    await clienteVentas(base).GET("/api/ventas/{id}", {
      params: { path: { id: editadaResumen.id } },
    })
  ).data!
  await expect(cambiarVenta(base, venta)).rejects.toThrow()
  await cambiarVenta(base, editada)
  expect(await listar()).toEqual([])
  await expect(registrar(base, entrada, "original")).rejects.toThrow()
})

it("devuelve el producto reemplazado y repone el stock al borrar sin duplicarlo", async () => {
  servidor.use(...handlers())
  const lapiz = "44444444-4444-4444-8444-444444444444"
  const productos = (producto_id: string, cantidad: number) => [{ producto_id, cantidad }]
  const comprar = (id: string, n: number) =>
    registrar(base, { ...entrada, productos: productos(id, n) }, crypto.randomUUID())
  const v = await comprar(productoDemo, 2)
  const leer = async () =>
    (
      await clienteVentas(base).GET("/api/ventas/{id}", {
        params: { path: { id: v.id } },
      })
    ).data!
  await cambiarVenta(base, v, productos(productoDemo, 10))
  await expect(comprar(productoDemo, 1)).rejects.toThrow()
  await expect(cambiarVenta(base, await leer(), productos(lapiz, 11))).rejects.toThrow()
  expect((await leer()).total).toBe(15000)
  await cambiarVenta(base, await leer(), productos(lapiz, 3))
  await comprar(productoDemo, 10)
  await expect(comprar(lapiz, 8)).rejects.toThrow()
  const editada = await leer()
  await cambiarVenta(base, editada)
  await expect(cambiarVenta(base, editada)).rejects.toThrow()
  await comprar(lapiz, 10)
  await expect(comprar(lapiz, 1)).rejects.toThrow()
})
