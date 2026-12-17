import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import type { UseFormRegister } from "react-hook-form"
import type { Entrada } from "./registro-venta.api"
import {
  formatoPesos,
  precioValido,
  resumirVenta,
  type ProductoSeleccionable,
} from "./resumen-venta"

type Items = NonNullable<Entrada["productos"]>
type Props = {
  register: UseFormRegister<Entrada>
  fields: { id: string }[]
  items: Items
  append: (item: Items[number]) => void
  remove: (i: number) => void
  productos?: readonly ProductoSeleccionable[]
  catalogo?: readonly ProductoSeleccionable[]
}
export function CamposProductos({
  register,
  fields,
  items,
  append,
  remove,
  productos,
  catalogo = productos,
}: Readonly<Props>) {
  return (
    <>
      {fields.map((campo, i) => {
        const selector = register(`productos.${i}.producto_id`, {
          setValueAs: (id: string) => id.trim().toLowerCase(),
        })
        const producto = catalogo?.find((p) => p.id === items[i]?.producto_id)
        const precio = producto?.precioVenta
        const subtotal =
          catalogo === undefined || !items[i] ? null : resumirVenta([items[i]], catalogo)
        return (
          <div
            key={campo.id}
            className="flex flex-wrap items-end gap-3 border-b border-slate-200 pb-3"
          >
            <label className="grid min-w-48 flex-1 gap-1">
              {productos === undefined ? "UUID producto" : "Producto"}
              {productos === undefined ? (
                <Input required {...selector} />
              ) : (
                <select required {...selector}>
                  <option value="">Seleccionar producto</option>
                  {productos.map((p) => (
                    <option
                      key={p.id}
                      value={p.id}
                      disabled={!precioValido(p.precioVenta)}
                    >
                      {p.nombre}
                      {p.sku ? ` (${p.sku})` : ""}
                      {!precioValido(p.precioVenta) ? " — sin precio" : ""}
                    </option>
                  ))}
                </select>
              )}
            </label>
            <label className="grid w-28 gap-1">
              Cantidad
              <Input
                type="number"
                min="1"
                max="1000000"
                required
                {...register(`productos.${i}.cantidad`, { valueAsNumber: true })}
              />
            </label>
            {catalogo !== undefined && (
              <div className="min-w-28 text-sm">
                {!productos && <p>{producto?.nombre}</p>}
                <p>
                  Unitario: {precioValido(precio) ? formatoPesos.format(precio) : "—"}
                </p>
                <p>Subtotal: {subtotal ? formatoPesos.format(subtotal.total) : "—"}</p>
              </div>
            )}
            <Button
              type="button"
              disabled={fields.length === 1}
              onClick={() => remove(i)}
            >
              Quitar
            </Button>
          </div>
        )
      })}
      {productos?.length === 0 && <output>No hay productos disponibles.</output>}
      <Button
        type="button"
        disabled={fields.length >= 100}
        onClick={() => append({ producto_id: "", cantidad: 1 })}
      >
        Agregar producto
      </Button>
    </>
  )
}
