import { ListaVentas } from "./lista-ventas"
import { Button } from "@/components/ui/button"
import { CamposProductos } from "./campos-productos"
import { useForm, useFieldArray, useWatch } from "react-hook-form"
import { useRegistroVenta } from "./use-registro-venta"
import type { Entrada } from "./registro-venta.api"
import { formatoPesos, resumirVenta, type ProductoSeleccionable } from "./resumen-venta"

export function RegistroVenta({
  urlBase,
  puedeOperar,
  productos,
}: {
  urlBase: string
  puedeOperar: boolean
  productos?: readonly ProductoSeleccionable[]
}) {
  const { register, control, handleSubmit, reset } = useForm<Entrada>({
    defaultValues: {
      medio_pago: "efectivo",
      productos: [{ producto_id: "", cantidad: 1 }],
    },
  })
  const { fields, append, remove } = useFieldArray({ control, name: "productos" })
  const items = useWatch({ control, name: "productos" }) ?? []
  const { enviar, reintentar, pendiente, mutacion } = useRegistroVenta(urlBase)
  const resumen = productos === undefined ? null : resumirVenta(items, productos)
  const puedeEnviar =
    puedeOperar &&
    !pendiente &&
    !mutacion.isPending &&
    !mutacion.isSuccess &&
    (productos === undefined || resumen !== null)

  function accionRegistro() {
    if (pendiente)
      return (
        <Button
          type="button"
          disabled={!puedeOperar || mutacion.isPending}
          onClick={reintentar}
        >
          {mutacion.isPending ? "Procesando venta…" : "Reintentar misma venta"}
        </Button>
      )
    if (mutacion.isSuccess)
      return (
        <Button
          type="button"
          disabled={!puedeOperar}
          onClick={() => {
            reset()
            mutacion.reset()
          }}
        >
          Registrar otra venta
        </Button>
      )
    return (
      <Button disabled={!puedeEnviar} type="submit">
        Registrar venta
      </Button>
    )
  }
  return (
    <main className="mx-auto max-w-3xl p-6">
      <h1 className="text-2xl font-bold">Registrar venta</h1>
      <p className="mt-2 text-sm">
        Selecciona los productos, cantidades y medio de pago.
      </p>
      <form
        className="mt-4 grid gap-4 rounded-lg border border-slate-200 bg-white p-4"
        onSubmit={handleSubmit((entrada) => {
          if (
            puedeOperar &&
            !mutacion.isSuccess &&
            (productos === undefined || resumirVenta(entrada.productos, productos))
          ) {
            enviar(entrada)
          }
        })}
      >
        <fieldset
          disabled={
            !puedeOperar || !!pendiente || mutacion.isPending || mutacion.isSuccess
          }
          className="grid gap-3"
        >
          <legend className="font-semibold">Detalle de productos</legend>
          <CamposProductos {...{ register, fields, items, append, remove, productos }} />
          <label className="grid gap-1">
            Medio de pago
            <select {...register("medio_pago")}>
              <option value="efectivo">Efectivo</option>
              <option value="debito">Débito</option>
              <option value="credito">Crédito</option>
              <option value="transferencia">Transferencia</option>
            </select>
          </label>
        </fieldset>
        {productos !== undefined && (
          <div className="rounded-md bg-slate-100 p-3" aria-live="polite">
            <p className="font-semibold">
              Total estimado: {resumen ? formatoPesos.format(resumen.total) : "—"}
            </p>
            <p className="text-sm">
              {resumen
                ? `${resumen.unidades} unidades. `
                : "Completa los productos y cantidades. "}
              El servidor confirma el precio final y la disponibilidad.
            </p>
          </div>
        )}
        {accionRegistro()}
      </form>
      {mutacion.isError && (
        <p role="alert" className="mt-3 rounded-md border border-red-300 bg-red-50 p-3">
          {pendiente
            ? "Resultado no confirmado. Reintenta la misma venta; no inicies otra para reemplazarla."
            : mutacion.error.message}
        </p>
      )}
      {mutacion.data && (
        <section
          className="mt-6 grid gap-2 rounded-lg border border-green-200 bg-white p-4"
          aria-live="polite"
        >
          <h2 className="font-semibold text-green-800">Venta confirmada</h2>
          <p className="break-all text-sm">ID de venta: {mutacion.data.id}</p>
          <p>Medio de pago: {mutacion.data.medio_pago}</p>
          <ul>
            {(mutacion.data.detalles ?? []).map((d) => (
              <li key={d.producto_id}>
                {d.nombre} × {d.cantidad}: {formatoPesos.format(d.subtotal)}
              </li>
            ))}
          </ul>
          <strong>Total confirmado: {formatoPesos.format(mutacion.data.total)}</strong>
        </section>
      )}
      <ListaVentas
        urlBase={urlBase}
        productos={productos}
        puedeOperar={puedeOperar}
        alCambiar={(id) => {
          if (mutacion.data?.id === id) {
            reset()
            mutacion.reset()
          }
        }}
      />
    </main>
  )
}
