import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useState } from "react"
import { useFieldArray, useForm } from "react-hook-form"
import { editar, listar, type Entrada } from "./registro-venta.api"
import { useRegistroVenta } from "./use-registro-venta"

const valoresIniciales: Entrada = {
  medio_pago: "efectivo",
  productos: [{ producto_id: "", cantidad: 1 }],
}

export function RegistroVenta({
  urlBase,
  puedeOperar,
}: {
  urlBase: string
  puedeOperar: boolean
}) {
  const { register, control, handleSubmit, reset } = useForm<Entrada>({
    defaultValues: valoresIniciales,
  })
  const { fields, append, remove } = useFieldArray({ control, name: "productos" })
  const { enviar, pendiente, mutacion } = useRegistroVenta(urlBase)
  const [editando, setEditando] = useState<{ id: string; clave: string }>()
  const queryClient = useQueryClient()
  const ventas = useQuery({ queryKey: ["ventas", urlBase], queryFn: () => listar(urlBase) })
  const actualizar = useMutation({
    mutationFn: (body: Entrada) => editar(urlBase, editando!.id, body, editando!.clave),
    onSuccess: () => {
      setEditando(undefined)
      reset(valoresIniciales)
      void queryClient.invalidateQueries({ queryKey: ["ventas", urlBase] })
    },
  })

  function comenzarEdicion(venta: NonNullable<typeof ventas.data>[number]) {
    actualizar.reset()
    setEditando({ id: venta.id, clave: crypto.randomUUID() })
    reset({
      medio_pago: venta.medio_pago as Entrada["medio_pago"],
      productos: (venta.detalles ?? []).map(({ producto_id, cantidad }) => ({
        producto_id,
        cantidad,
      })),
    })
  }

  function cancelarEdicion() {
    setEditando(undefined)
    reset(valoresIniciales)
  }

  const enviarFormulario = editando
    ? (body: Entrada) => actualizar.mutate(body)
    : enviar

  return (
    <main className="mx-auto max-w-3xl p-6">
      <h1 className="text-2xl font-bold">
        {editando ? "Editar venta" : "Registrar venta"}
      </h1>
      <form className="mt-4 grid gap-4" onSubmit={handleSubmit(enviarFormulario)}>
        <fieldset
          disabled={
            !puedeOperar ||
            !!pendiente ||
            mutacion.isPending ||
            actualizar.isPending
          }
          className="grid gap-3"
        >
          {fields.map((campo, i) => (
            <div key={campo.id} className="flex flex-wrap gap-2">
              <label>
                UUID producto{" "}
                <input required {...register(`productos.${i}.producto_id`)} />
              </label>
              <label>
                Cantidad{" "}
                <input
                  type="number"
                  min="1"
                  max="1000000"
                  required
                  {...register(`productos.${i}.cantidad`, { valueAsNumber: true })}
                />
              </label>
              <button type="button" disabled={fields.length === 1} onClick={() => remove(i)}>
                Quitar
              </button>
            </div>
          ))}
          <button type="button" disabled={fields.length >= 100} onClick={() => append({ producto_id: "", cantidad: 1 })}>
            Agregar producto
          </button>
          <label>
            Medio de pago{" "}
            <select {...register("medio_pago")}>
              <option value="efectivo">Efectivo</option>
              <option value="debito">Débito</option>
              <option value="credito">Crédito</option>
              <option value="transferencia">Transferencia</option>
            </select>
          </label>
        </fieldset>
        <div className="flex gap-2">
          <button disabled={!puedeOperar || mutacion.isPending || actualizar.isPending} type="submit">
            {editando ? "Guardar cambios" : pendiente ? "Reintentar misma venta" : "Registrar venta"}
          </button>
          {editando && <button type="button" onClick={cancelarEdicion}>Cancelar edición</button>}
        </div>
      </form>
      {mutacion.isError && <p role="alert">{mutacion.error.message}</p>}
      {actualizar.isError && <p role="alert">{actualizar.error.message}</p>}
      {mutacion.data && (
        <section className="mt-6">
          <h2>Venta confirmada</h2>
          <p>{mutacion.data.id}</p>
          <ul>
            {(mutacion.data.detalles ?? []).map((d) => (
              <li key={d.producto_id}>{d.nombre} × {d.cantidad}: ${d.subtotal}</li>
            ))}
          </ul>
          <strong>Total: ${mutacion.data.total}</strong>
        </section>
      )}
      <section className="mt-8">
        <h2 className="text-xl font-semibold">Ventas confirmadas</h2>
        {ventas.isError && <p role="alert">No se pudieron cargar las ventas.</p>}
        <ul className="mt-3 grid gap-2">
          {ventas.data?.map((venta) => (
            <li key={venta.id} className="flex flex-wrap items-center justify-between gap-3 rounded border p-3">
              <span>{new Date(venta.fecha).toLocaleString()} · ${venta.total} · {venta.medio_pago}</span>
              <button type="button" disabled={!puedeOperar || !!pendiente || actualizar.isPending} onClick={() => comenzarEdicion(venta)}>
                Editar
              </button>
            </li>
          ))}
        </ul>
      </section>
    </main>
  )
}
