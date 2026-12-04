import { useRef, useState } from "react"
import { useMutation, useQueryClient } from "@tanstack/react-query"
import { puedeCorregir, registrar, type Entrada } from "./registro-venta.api"

type Pendiente = { entrada: Entrada; clave: string }
type Intento = Pendiente & { esReintento: boolean }

export function useRegistroVenta(urlBase: string) {
  const [pendiente, setPendiente] = useState<Pendiente>()
  const enCurso = useRef(false)
  const cache = useQueryClient()
  const mutacion = useMutation({
    mutationFn: (p: Intento) => registrar(urlBase, p.entrada, p.clave),
    onSuccess: () => {
      setPendiente(undefined)
      void cache.invalidateQueries({ queryKey: ["ventas", urlBase] })
    },
    onError: (error, intento) => {
      if (puedeCorregir(error, intento.esReintento)) setPendiente(undefined)
    },
    onSettled: () => {
      void cache.invalidateQueries({ queryKey: ["inventario-dev"] })
      enCurso.current = false
    },
  })

  function ejecutar(p: Pendiente, esReintento: boolean) {
    if (enCurso.current) return
    enCurso.current = true
    setPendiente(p)
    mutacion.mutate({ ...p, esReintento })
  }

  function enviar(entrada: Entrada) {
    if (pendiente) return
    ejecutar({ entrada: structuredClone(entrada), clave: crypto.randomUUID() }, false)
  }

  function reintentar() {
    if (pendiente) ejecutar(pendiente, true)
  }

  return { enviar, reintentar, pendiente, mutacion }
}
