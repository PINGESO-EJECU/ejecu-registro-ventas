import { CamposProductos } from "./campos-productos"
import { useState } from "react"
import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query"
import { useForm, useWatch, useFieldArray } from "react-hook-form"
import {
  cambiarVenta,
  clienteVentas,
  type Entrada,
  type Venta,
} from "./registro-venta.api"
import { formatoPesos, resumirVenta, type ProductoSeleccionable } from "./resumen-venta"

type Opciones = { urlBase: string; productos?: readonly ProductoSeleccionable[] }
type Cambio = { venta: Venta; borrar: boolean }
const pesos = formatoPesos.format
const tamanoPagina = 10
const pagos: Record<string, string> = {
  debito: "Débito",
  credito: "Crédito",
  transferencia: "Transferencia",
  efectivo: "Efectivo",
}

export function ListaVentas({
  urlBase,
  productos,
  puedeOperar,
  alCambiar,
}: Opciones & { puedeOperar: boolean; alCambiar: (id: string) => void }) {
  const cache = useQueryClient()
  const [paginaActual, setPaginaActual] = useState(1)
  const [cambio, setCambio] = useState<Cambio>()
  const [aviso, setAviso] = useState("")
  const [cargandoCambio, setCargandoCambio] = useState(false)
  const lista = useQuery({
    queryKey: ["ventas", urlBase, paginaActual],
    enabled: !cambio,
    queryFn: async ({ signal }) => {
      const { data, response } = await clienteVentas(urlBase).GET("/api/ventas", {
        signal,
        params: { query: { pagina: paginaActual, tamano: tamanoPagina } },
      })
      if (!response.ok || !data)
        throw new Error("No se pudieron consultar las ventas (" + response.status + ").")
      return {
        items: data.items ?? [],
        total: data.total,
        pagina: data.pagina,
        tamano: data.tamano,
      }
    },
    retry: false,
  })
  const items = lista.data?.items ?? []
  const total = lista.data?.total ?? 0
  const totalPaginas = Math.max(1, Math.ceil(total / tamanoPagina))

  const guardar = useMutation({
    mutationFn: ({ venta, items: prods }: { venta: Venta; items?: Entrada["productos"] }) =>
      cambiarVenta(urlBase, venta, prods),
    onError: async () => {
      const idActual = cambio?.venta.id
      if (!idActual) return
      const { data, response } = await clienteVentas(urlBase).GET("/api/ventas/{id}", {
        params: { path: { id: idActual } },
      })
      if (response.status === 404) {
        setCambio(undefined)
        setAviso("La venta ya no existe. Revisa el listado actualizado.")
        void lista.refetch()
        return
      }
      if (data?.cambio_pendiente) {
        setCambio({ venta: data, borrar: data.cambio_pendiente.borrar })
      }
    },
    onSettled: () => {
      void cache.invalidateQueries({ queryKey: ["inventario-dev"] })
    },
    onSuccess: (_, { venta, items: prods }) => {
      setCambio(undefined)
      setAviso(prods ? "Venta actualizada." : "Venta eliminada.")
      alCambiar(venta.id)
      if (!prods && items.length === 1 && paginaActual > 1) {
        setPaginaActual(paginaActual - 1)
      }
      void cache.invalidateQueries({ queryKey: ["ventas", urlBase] })
    },
  })

  async function abrir(id: string, borrar: boolean) {
    guardar.reset()
    setAviso("")
    setCargandoCambio(true)
    try {
      const { data, response } = await clienteVentas(urlBase).GET("/api/ventas/{id}", {
        params: { path: { id } },
      })
      if (!response.ok || !data) {
        setAviso("No se pudo cargar el detalle de la venta (" + response.status + ").")
        return
      }
      setCambio({
        venta: data,
        borrar: data.cambio_pendiente ? data.cambio_pendiente.borrar : borrar,
      })
    } finally {
      setCargandoCambio(false)
    }
  }

  return (
    <section aria-labelledby="titulo-ventas" className="mt-10 grid gap-3">
      <header className="flex items-center justify-between gap-3">
        <h2 id="titulo-ventas" className="text-xl font-bold">
          Ventas confirmadas
        </h2>
        <button
          type="button"
          disabled={!!cambio || lista.isFetching || cargandoCambio}
          onClick={() => void lista.refetch()}
        >
          Actualizar
        </button>
      </header>
      {aviso && <output className="text-green-800">{aviso}</output>}
      {(lista.isFetching || cargandoCambio) && <output>Cargando ventas…</output>}
      {lista.error && <p role="alert">{lista.error.message}</p>}
      {!lista.isFetching && lista.data && items.length === 0 && (
        <p>No hay ventas en esta página.</p>
      )}
      {items.map((v) => (
        <article key={v.id} className="rounded-xl border border-slate-200 bg-white p-4">
          <div className="flex flex-wrap items-center gap-2">
            <div className="mr-auto">
              <h3 className="font-semibold" title={v.id}>
                Venta #{v.id.slice(0, 8)}
              </h3>
              <p className="text-sm text-slate-600">
                {new Date(v.fecha).toLocaleString("es-CL")} · {pagos[v.medio_pago]}
                {v.estado === "anulada" ? " · Anulada" : ""}
              </p>
            </div>
            <strong className="mr-2">{pesos(v.total)}</strong>
            {puedeOperar &&
              v.estado !== "anulada" &&
              [false, true].map((borrar) => {
                const accion = borrar ? "Eliminar" : "Editar"
                return (
                  <button
                    type="button"
                    key={accion}
                    title={accion}
                    aria-label={accion + " venta " + v.id}
                    disabled={!!cambio || lista.isFetching || cargandoCambio}
                    onClick={() => void abrir(v.id, borrar)}
                    className={
                      borrar
                        ? "text-red-700 hover:bg-red-50"
                        : "text-blue-700 hover:bg-blue-50"
                    }
                  >
                    <svg
                      aria-hidden="true"
                      width="20"
                      height="20"
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.8"
                      strokeLinejoin="round"
                      strokeLinecap="round"
                    >
                      <path
                        d={
                          borrar
                            ? "M3 6h18M9 6V3h6v3M5 6l1 15h12l1-15M10 10v7m4-7v7"
                            : "M3 21l1-5L17 3l4 4L8 20zM14 6l4 4"
                        }
                      />
                    </svg>
                  </button>
                )
              })}
          </div>
          <ul className="mt-3 border-t border-slate-100 pt-2 text-sm">
            {v.detalle?.map((d) => (
              <li key={d.producto_id} className="flex justify-between gap-3">
                <span>
                  {d.nombre} · {d.cantidad} × {pesos(d.precio_unitario)}
                </span>
                <span>{pesos(d.subtotal)}</span>
              </li>
            ))}
          </ul>
          {cambio?.venta.id === v.id && (
            <PanelCambio
              v={cambio.venta}
              cambio={cambio}
              urlBase={urlBase}
              productos={productos}
              puedeOperar={puedeOperar}
              guardar={guardar}
              cerrar={() => setCambio(undefined)}
            />
          )}
        </article>
      ))}
      {totalPaginas > 1 && (
        <nav aria-label="Páginas de ventas" className="flex items-center justify-between">
          <button
            type="button"
            disabled={!!cambio || paginaActual <= 1}
            onClick={() => setPaginaActual(paginaActual - 1)}
          >
            Anterior
          </button>
          Página {paginaActual} de {totalPaginas}
          <button
            type="button"
            disabled={!!cambio || paginaActual >= totalPaginas}
            onClick={() => setPaginaActual(paginaActual + 1)}
          >
            Siguiente
          </button>
        </nav>
      )}
    </section>
  )
}

type PanelProps = Opciones & {
  v: Venta
  cambio: Cambio
  puedeOperar: boolean
  cerrar: () => void
  guardar: {
    isPending: boolean
    error: Error | null
    mutate: (datos: { venta: Venta; items?: Entrada["productos"] }) => void
  }
}

export function PanelCambio({
  v,
  cambio,
  urlBase,
  productos,
  puedeOperar,
  guardar,
  cerrar,
}: Readonly<PanelProps>) {
  return (
    <fieldset
      disabled={guardar.isPending || !puedeOperar}
      className="mt-4 grid gap-3 rounded-lg bg-slate-50 p-3"
    >
      <legend className="font-semibold">
        {cambio.borrar ? "¿Eliminar esta venta definitivamente?" : "Editar productos"}
      </legend>
      <p className="text-sm text-amber-900">
        {cambio.borrar &&
          "Se borrarán también los detalles, la auditoría y los movimientos locales. "}
        {cambio.borrar
          ? "Se devolverán las unidades al stock."
          : "El stock se ajustará según las cantidades que guardes."}
      </p>
      {v.cambio_pendiente?.productos?.map((i) => (
        <p key={i.producto_id} className="text-sm">
          {productos?.find((p) => p.id === i.producto_id)?.nombre ??
            v.detalles?.find((d) => d.producto_id === i.producto_id)?.nombre ??
            i.producto_id}{" "}
          × {i.cantidad}
        </p>
      ))}
      <AccionCambio {...{ v, cambio, urlBase, productos, guardar }} />
      {guardar.error && (
        <p role="alert" className="text-red-700">
          {guardar.error.message}
        </p>
      )}
      {guardar.isPending && <output>Procesando…</output>}
      <button type="button" onClick={cerrar}>
        {v.cambio_pendiente ? "Cerrar" : "Cancelar"}
      </button>
    </fieldset>
  )
}
function AccionCambio({
  v,
  cambio,
  urlBase,
  productos,
  guardar,
}: Readonly<Omit<PanelProps, "cerrar" | "puedeOperar">>) {
  if (v.cambio_pendiente)
    return (
      <button
        type="button"
        onClick={() =>
          guardar.mutate({
            venta: v,
            items: v.cambio_pendiente?.borrar
              ? undefined
              : (v.cambio_pendiente?.productos ?? []),
          })
        }
      >
        Reintentar {v.cambio_pendiente.borrar ? "borrado" : "edición"} pendiente
      </button>
    )
  if (cambio.borrar)
    return (
      <button
        type="button"
        className="bg-red-700 text-white"
        onClick={() => guardar.mutate({ venta: cambio.venta })}
      >
        Eliminar definitivamente
      </button>
    )
  return (
    <Editor
      venta={cambio.venta}
      urlBase={urlBase}
      productos={productos}
      enviar={(items) => guardar.mutate({ venta: cambio.venta, items })}
    />
  )
}
function Editor({
  venta,
  urlBase,
  productos,
  enviar,
}: Opciones & { venta: Venta; enviar: (items: Entrada["productos"]) => void }) {
  const originales = venta.detalles ?? []
  const { control, register, handleSubmit } = useForm<Entrada>({
    defaultValues: {
      productos: originales.map(({ producto_id, cantidad }) => ({
        producto_id,
        cantidad,
      })),
    },
  })
  const { fields, append, remove } = useFieldArray({ control, name: "productos" })
  const items = useWatch({ control, name: "productos" }) ?? []
  const opciones = new Map(productos?.map((p) => [p.id, p]))
  for (const d of originales)
    opciones.set(d.producto_id, {
      id: d.producto_id,
      nombre: d.nombre,
      precioVenta: d.precio_unitario,
    })
  const nuevos = [...new Set(items.map((i) => i.producto_id))].filter(
    (id) => !opciones.has(id) && id?.length === 36,
  )
  const precios = useQueries({
    queries: nuevos.map((id) => ({
      queryKey: ["precio", urlBase, id],
      retry: false,
      queryFn: async () => {
        const { data } = await clienteVentas(urlBase).GET("/api/ventas/productos/{id}", {
          params: { path: { id } },
        })
        if (!data) throw new Error("No se pudo consultar el precio. Revisa el UUID.")
        return { id, nombre: data.nombre, precioVenta: data.precio_venta }
      },
    })),
  })
  for (const p of precios) if (p.data) opciones.set(p.data.id, p.data)
  const catalogo = [...opciones.values()]
  const resumen = resumirVenta(items, catalogo)
  return (
    <form
      className="grid gap-3"
      onSubmit={handleSubmit((datos) => {
        if (resumirVenta(datos.productos, catalogo)) enviar(datos.productos)
      })}
    >
      <CamposProductos
        {...{ register, fields, items, append, remove, catalogo }}
        productos={productos ? catalogo : undefined}
      />
      {precios.some((p) => p.isError) && (
        <p role="alert">No se pudo consultar el precio. Revisa el UUID.</p>
      )}
      <strong aria-live="polite">
        Total estimado {resumen ? pesos(resumen.total) : "—"}
      </strong>
      <button type="submit" className="bg-blue-700 text-white" disabled={!resumen}>
        Guardar cambios
      </button>
    </form>
  )
}
