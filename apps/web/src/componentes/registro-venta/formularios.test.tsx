import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { renderToStaticMarkup } from "react-dom/server"
import type { ReactNode } from "react"
import { expect, it } from "vitest"
import { RegistroVenta } from "./registro-venta"
import { PanelCambio } from "./lista-ventas"
import { productosDemo } from "../../mocks/productos-demo"
import type { Venta } from "./registro-venta.api"

const venta: Venta = {
  id: "11111111-1111-4111-8111-111111111111",
  version: "v1",
  estado: "confirmada",
  medio_pago: "debito",
  vendedor_id: "usuario",
  fecha: "2026-01-01T00:00:00Z",
  total: 2400,
  detalles: [
    {
      producto_id: productosDemo[0].id,
      nombre: "Cuaderno original",
      precio_unitario: 1200,
      costo_unitario: 900,
      cantidad: 2,
      subtotal: 2400,
    },
  ],
}
function mostrar(vista: ReactNode, ventas: Venta[] = []) {
  const cliente = new QueryClient()
  const items = ventas.slice(0, 10).map((v) => ({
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
  cliente.setQueryData(["ventas", "", 1], {
    items,
    pagina: 1,
    tamano: 10,
    total: ventas.length,
  })
  return renderToStaticMarkup(
    <QueryClientProvider client={cliente}>{vista}</QueryClientProvider>,
  )
}
it("muestra el catálogo, bloquea productos sin precio y permite operar ventas confirmadas", () => {
  const html = mostrar(
    <RegistroVenta
      urlBase=""
      puedeOperar
      productos={[...productosDemo, { id: "otro", nombre: "Agenda", sku: "AG" }]}
    />,
    [venta],
  )
  expect(html).toContain("Agenda (AG) — sin precio")
  expect(html).toMatch(/<option[^>]*disabled[^>]*>Agenda/)
  expect(html).toContain("Editar venta " + venta.id)
  expect(html).toContain("Eliminar venta " + venta.id)
  expect(html).toContain("Cuaderno original")
})
it("sin permisos bloquea el formulario y oculta las acciones", () => {
  const html = mostrar(<RegistroVenta urlBase="" puedeOperar={false} />, [venta])
  expect(html).toContain("UUID producto")
  expect(html).toMatch(/<fieldset[^>]*disabled/)
  expect(html).not.toContain("Editar venta")
  expect(html).not.toContain("Eliminar venta")
})
it("distingue un catálogo vacío y un listado sin resultados", () => {
  const html = mostrar(<RegistroVenta urlBase="" puedeOperar productos={[]} />)
  expect(html).toContain("No hay productos disponibles")
  expect(html).toContain("No hay ventas")
})
it("pagina el listado usando pagina y total de PaginaVentas", () => {
  const ventas = Array.from({ length: 11 }, (_, i) => ({
    ...venta,
    id: String(i),
  }))
  const html = mostrar(<RegistroVenta urlBase="" puedeOperar />, ventas)
  expect(html.match(/<article/g)).toHaveLength(10)
  expect(html).toContain("Siguiente")
  expect(html).toContain("Página 1 de 2")
})
it("el editor conserva el precio histórico aunque cambie el catálogo", () => {
  for (const productos of [productosDemo, undefined]) {
    const html = mostrar(<PanelCambio {...panel} productos={productos} />)
    expect(html).toContain("Cuaderno original")
    expect(html).toContain("$1.200")
    expect(html).toContain("$2.400")
    expect(html).not.toContain("$3.000")
  }
})

const panel = {
  v: venta,
  cambio: { venta, borrar: false },
  urlBase: "",
  puedeOperar: true,
  cerrar: () => {},
  guardar: { isPending: false, error: null, mutate: () => {} },
}
it("pide confirmación antes de borrar y bloquea las acciones durante el envío", () => {
  const html = mostrar(
    <PanelCambio
      {...panel}
      cambio={{ venta, borrar: true }}
      guardar={{ ...panel.guardar, isPending: true }}
    />,
  )
  expect(html).toContain("Eliminar definitivamente")
  expect(html).toContain("Se devolverán las unidades")
  expect(html).toContain("Cancelar")
  expect(html).toMatch(/<fieldset[^>]*disabled/)
  expect(html).not.toContain("Guardar cambios")
})
it("recupera las cantidades pendientes y muestra los errores sin aceptar otra edición", () => {
  const pendiente = {
    usuario: "yo",
    borrar: false,
    productos: [
      { producto_id: productosDemo[0].id, cantidad: 3 },
      { producto_id: productosDemo[1].id, cantidad: 2 },
      { producto_id: "desconocido", cantidad: 1 },
    ],
  }
  const html = mostrar(
    <PanelCambio
      {...panel}
      productos={[productosDemo[1]]}
      v={{ ...venta, cambio_pendiente: pendiente }}
      guardar={{ ...panel.guardar, error: new Error("Sin conexión") }}
    />,
  )
  expect(html).toContain("Reintentar edición pendiente")
  expect(html).toContain("Cuaderno original × 3")
  expect(html).toContain("Lápiz de prueba × 2")
  expect(html).toContain("desconocido × 1")
  expect(html).toContain("Sin conexión")
  expect(html).not.toContain("Guardar cambios")
})
it("un borrado pendiente ofrece reintento en lugar de una nueva eliminación", () => {
  const v = {
    ...venta,
    cambio_pendiente: { usuario: "yo", borrar: true, productos: null },
  }
  const html = mostrar(
    <PanelCambio {...panel} v={v} cambio={{ venta: v, borrar: true }} />,
  )
  expect(html).toContain("Reintentar borrado pendiente")
  expect(html).not.toContain("Eliminar definitivamente")
})

it("solo guardar envía el formulario de edición y los avisos usan output", () => {
  const editor = mostrar(<PanelCambio {...panel} productos={productosDemo} />)
  expect(editor.match(/<button[^>]*type="submit"/g)).toHaveLength(1)
  expect(editor).toMatch(/<button[^>]*type="submit"[^>]*>Guardar cambios/)
  const registro = mostrar(<RegistroVenta urlBase="" puedeOperar productos={[]} />, [
    venta,
  ])
  expect(registro).toContain("<output>No hay productos disponibles.</output>")
  for (const boton of (registro + editor).match(/<button[^>]*>/g) ?? []) {
    expect(boton).toMatch(/type="(button|submit)"/)
  }
})
