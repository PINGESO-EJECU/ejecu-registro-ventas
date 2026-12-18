import { readFileSync, writeFileSync, existsSync } from "node:fs"

const leer = (ruta) => readFileSync(ruta, "utf8").trimEnd().split(/\r?\n/)
const [modo, ...perfil] = leer("coverage.out")
if (modo !== "mode: set") throw new Error("Se requiere un perfil Go en modo set")
const modulo = leer("apps/api/go.mod")[0].replace(/^module /, "") + "/"
const bloques = new Map()
const archivos = new Map()

// -coverpkg emite el mismo bloque para varios binarios. Basta que uno lo ejecute.
for (const linea of perfil) {
  const [ubicacion, sentencias, visitas] = linea.split(" ")
  const [origen, rango] = ubicacion.split(":")
  if (!origen.startsWith(modulo) || !rango || !/^[01]$/.test(visitas))
    throw new Error("Perfil Go inesperado: " + linea)
  const ruta = "apps/api/" + origen.slice(modulo.length)
  if (ruta.includes("/internal/repository/") || ruta.endsWith("/client.gen.go")) continue
  if (!archivos.has(ruta)) archivos.set(ruta, leer(ruta))
  const clave = ruta + ":" + rango + " " + sentencias
  bloques.set(clave, Math.max(bloques.get(clave) ?? 0, Number(visitas)))
}

const go = new Map()
const salida = [modo]
for (const [bloque, visitas] of bloques) {
  salida.push(bloque + " " + visitas)
  const [ruta, inicio, , fin, columna] = bloque
    .match(/^(.+):(\d+)\.(\d+),(\d+)\.(\d+)/)
    .slice(1)
  const fuente = archivos.get(ruta)
  for (let n = Number(inicio); n <= Number(fin) - Number(columna === "1"); n++) {
    const texto = fuente[n - 1].trim()
    if (!texto || texto.startsWith("//")) continue
    const clave = ruta + ":" + n
    go.set(clave, Math.max(go.get(clave) ?? 0, visitas))
  }
}
writeFileSync("coverage-sonar.out", salida.join("\n") + "\n")

const web = []
for (const linea of leer("apps/web/coverage/lcov.info")) {
  if (linea.startsWith("SF:")) {
    const ruta = linea.slice(3).replaceAll("\\", "/")
    if (!ruta.startsWith("apps/web/src/") || !existsSync(ruta))
      throw new Error("Ruta LCOV inválida: " + ruta)
  }
  if (linea.startsWith("DA:")) web.push(Number(linea.split(",")[1]) > 0)
  if (linea.startsWith("BRDA:")) web.push(Number(linea.split(",")[3]) > 0)
}

function medir(nombre, valores) {
  if (!valores.length) throw new Error("Sin reporte para " + nombre)
  const cubiertos = valores.filter(Boolean).length
  const porcentaje = (100 * cubiertos) / valores.length
  console.log(nombre, porcentaje.toFixed(2) + "%", cubiertos + "/" + valores.length)
  return porcentaje
}
medir("Go (líneas)", [...go.values()])
medir("Web (líneas y ramas)", web)
if (medir("Total estimado", [...go.values(), ...web]) < 60) {
  throw new Error("La cobertura combinada es inferior al 60%")
}
