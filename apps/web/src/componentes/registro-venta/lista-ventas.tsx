import { useState } from "react"
import { useMutation, useQueries, useQuery, useQueryClient } from "@tanstack/react-query"
import { useForm, useWatch, useFieldArray } from "react-hook-form"
import { cambiarVenta, clienteVentas, type Entrada, type Venta } from "./registro-venta.api"
import {
  formatoPesos,
  precioValido,
  resumirVenta,
  type ProductoSeleccionable,
} from "./resumen-venta"

type Opciones = { urlBase: string; productos?: readonly ProductoSeleccionable[] }
type Cambio = { venta: Venta; borrar: boolean }
const pesos = formatoPesos.format
const pagina = 10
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
  const [desde, setDesde] = useState(0)
  const [cambio, setCambio] = useState<Cambio>()
  const [aviso, setAviso] = useState("")
  const lista = useQuery({
    queryKey: ["ventas", urlBase, desde],
    enabled: !cambio,
    queryFn: async ({ signal }) => {
      const { data, response } = await clienteVentas(urlBase).GET("/api/ventas", {
        signal,
        params: { query: { limite: pagina + 1, desplazamiento: desde } },
      })
      if (!response.ok)
        throw new Error("No se pudieron consultar las ventas (" + response.status + ").")
      return data ?? []
    },
    retry: false,
  })
  const guardar = useMutation({
    mutationFn: ({ venta, items }: { venta: Venta; items?: Entrada["productos"] }) =>
      cambiarVenta(urlBase, venta, items),
    onError: async () => {
      const { data } = await lista.refetch()
      const actual = data?.find((v) => v.id === cambio?.venta.id)
      if (actual?.cambio_pendiente)
        setCambio({ venta: actual, borrar: actual.cambio_pendiente.borrar })
      if (data && !data.some((v) => v.id === cambio?.venta.id)) {
        setCambio(undefined)
        setAviso("La venta ya no aparece en esta página. Revisa el listado actualizado.")
      }
    },
    onSettled: () => {
      void cache.invalidateQueries({ queryKey: ["inventario-dev"] })
    },
    onSuccess: (_, { venta, items }) => {
      setCambio(undefined)
      setAviso(items ? "Venta actualizada." : "Venta eliminada.")
      alCambiar(venta.id)
      if (!items && lista.data?.length === 1 && desde > 0) setDesde(desde - pagina)
      void cache.invalidateQueries({ queryKey: ["ventas", urlBase] })
    },
  })
  function abrir(venta: Venta, borrar: boolean) {
    guardar.reset()
    setAviso("")
    setCambio({ venta, borrar })
  }
  return (
    <section aria-labelledby="titulo-ventas" className="mt-10 grid gap-3">
      <header className="flex items-center justify-between gap-3">
        <h2 id="titulo-ventas" className="text-xl font-bold">
          Ventas confirmadas
        </h2>
        <button disabled={!!cambio || lista.isFetching} onClick={() => void lista.refetch()}>
          Actualizar
        </button>
      </header>
      {aviso && (
        <p role="status" className="text-green-800">
          {aviso}
        </p>
      )}
      {lista.isFetching && <p role="status">Cargando ventas…</p>}
      {lista.error && <p role="alert">{lista.error.message}</p>}
      {lista.data?.length === 0 && <p>No hay ventas en esta página.</p>}
      {lista.data?.slice(0, pagina).map((v) => (
        <article key={v.id} className="rounded-xl border border-slate-200 bg-white p-4">
          <div className="flex flex-wrap items-center gap-2">
            <div className="mr-auto">
              <h3 className="font-semibold" title={v.id}>
                Venta #{v.id.slice(0, 8)}
              </h3>
              <p className="text-sm text-slate-600">
                {new Date(v.fecha).toLocaleString("es-CL")} · {pagos[v.medio_pago]}
              </p>
            </div>
            <strong className="mr-2">{pesos(v.total)}</strong>
            {puedeOperar &&
              (v.cambio_pendiente ? [v.cambio_pendiente.borrar] : [false, true]).map((borrar) => {
                const accion = borrar ? "Eliminar" : "Editar"
                return (
                  <button
                    key={accion}
                    title={accion}
                    aria-label={accion + " venta " + v.id}
                    disabled={!!cambio || lista.isFetching}
                    onClick={() => abrir(v, borrar)}
                    className={
                      borrar ? "text-red-700 hover:bg-red-50" : "text-blue-700 hover:bg-blue-50"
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
            {v.detalles?.map((d) => (
              <li key={d.producto_id} className="flex justify-between gap-3">
                <span>
                  {d.nombre} · {d.cantidad} × {pesos(d.precio_unitario)}
                </span>
                <span>{pesos(d.subtotal)}</span>
              </li>
            ))}
          </ul>
          {v.cambio_pendiente && (
            <p role="status" className="mt-2 text-amber-900">
              Sincronización pendiente. El usuario que inició el cambio debe reintentar{" "}
              {v.cambio_pendiente.borrar ? "el borrado" : "la edición"}.
            </p>
          )}
          {cambio?.venta.id === v.id && (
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
              {v.cambio_pendiente ? (
                <button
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
              ) : cambio.borrar ? (
                <button
                  className="bg-red-700 text-white"
                  onClick={() => guardar.mutate({ venta: cambio.venta })}
                >
                  Eliminar definitivamente
                </button>
              ) : (
                <Editor
                  venta={cambio.venta}
                  urlBase={urlBase}
                  productos={productos}
                  enviar={(items) => guardar.mutate({ venta: cambio.venta, items })}
                />
              )}
              {guardar.error && (
                <p role="alert" className="text-red-700">
                  {guardar.error.message}
                </p>
              )}
              {guardar.isPending && <p role="status">Procesando…</p>}
              <button onClick={() => setCambio(undefined)}>
                {v.cambio_pendiente ? "Cerrar" : "Cancelar"}
              </button>
            </fieldset>
          )}
        </article>
      ))}
      {(desde > 0 || (lista.data?.length ?? 0) > pagina) && (
        <nav aria-label="Páginas de ventas" className="flex items-center justify-between">
          <button disabled={!!cambio || !desde} onClick={() => setDesde(desde - pagina)}>
            Anterior
          </button>
          Página {desde / pagina + 1}
          <button
            disabled={!!cambio || (lista.data?.length ?? 0) <= pagina}
            onClick={() => setDesde(desde + pagina)}
          >
            Siguiente
          </button>
        </nav>
      )}
    </section>
  )
}

function Editor({
  venta,
  urlBase,
  productos,
  enviar,
}: Opciones & { venta: Venta; enviar: (items: Entrada["productos"]) => void }) {
  const originales = venta.detalles ?? []
  const { control, register, handleSubmit } = useForm<Pick<Entrada, "productos">>({
    defaultValues: {
      productos: originales.map(({ producto_id, cantidad }) => ({ producto_id, cantidad })),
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
      {fields.map((f, i) => {
        const campo = register(`productos.${i}.producto_id`, {
          setValueAs: (id: string) => id.trim().toLowerCase(),
        })
        const p = opciones.get(items[i]?.producto_id)
        const sub = items[i] && resumirVenta([items[i]], catalogo)
        return (
          <div key={f.id} className="flex flex-wrap items-end gap-2">
            <label className="grid min-w-0 flex-1">
              {productos ? "Producto" : "UUID producto"}
              {productos ? (
                <select required className="w-full bg-white" {...campo}>
                  <option value="">Seleccionar</option>
                  {catalogo.map((o) => (
                    <option key={o.id} value={o.id} disabled={!precioValido(o.precioVenta)}>
                      {o.nombre}
                    </option>
                  ))}
                </select>
              ) : (
                <input required className="w-full bg-white" {...campo} />
              )}
            </label>
            <label className="grid">
              Cantidad
              <input
                className="w-24 bg-white"
                required
                type="number"
                min={1}
                max={1000000}
                {...register(`productos.${i}.cantidad`, { valueAsNumber: true })}
              />
            </label>
            <button type="button" disabled={fields.length === 1} onClick={() => remove(i)}>
              Quitar
            </button>
            <p className="w-full text-sm">
              {!productos && p?.nombre} · Unitario{" "}
              {precioValido(p?.precioVenta) ? pesos(p.precioVenta) : "—"} · Subtotal{" "}
              {sub ? pesos(sub.total) : "—"}
            </p>
          </div>
        )
      })}
      {precios.some((p) => p.isError) && (
        <p role="alert">No se pudo consultar el precio. Revisa el UUID.</p>
      )}
      <button
        type="button"
        disabled={fields.length >= 100}
        onClick={() => append({ producto_id: "", cantidad: 1 })}
      >
        Agregar producto
      </button>
      <strong aria-live="polite">Total estimado {resumen ? pesos(resumen.total) : "—"}</strong>
      <button className="bg-blue-700 text-white" disabled={!resumen}>
        Guardar cambios
      </button>
    </form>
  )
}
