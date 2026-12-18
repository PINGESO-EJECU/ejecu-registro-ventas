# Registro de Venta — Grupo 9

Microservicio encargado de gestionar el registro de ventas, administrar el detalle de cada operación y coordinar la actualización del stock de productos.

## 1. Descripción del proyecto

**Registro de Venta** es un microservicio desarrollado como parte del proyecto de Desarrollo de Aplicaciones de Software (DAS).

Su responsabilidad principal es registrar las ventas realizadas, incluyendo los productos involucrados, sus cantidades, los montos correspondientes y el medio de pago utilizado.

El servicio se comunica con otros microservicios mediante APIs REST, sin acceder directamente a sus bases de datos.

## 2. Responsabilidades

Las funcionalidades principales del microservicio son:

- **Detalle de venta:** registrar y consultar la información de cada venta, incluyendo los productos y cantidades.
- **Medio de pago:** registrar el medio de pago utilizado en cada operación.
- **Descuento de stock:** coordinar la actualización de las existencias de productos después de confirmar una venta.

## 3. Integración con otros microservicios

El servicio requiere comunicarse con los siguientes grupos:

| Grupo   | Microservicio     | Responsabilidad                            |
| ------- | ----------------- | ------------------------------------------ |
| Grupo 3 | Productos         | Proporcionar información de los productos. |
| Grupo 8 | Stock             | Gestionar y actualizar las existencias.    |
| Grupo 9 | Registro de Venta | Registrar y consultar las ventas.          |

Las integraciones se realizarán mediante contratos OpenAPI y solicitudes HTTP REST.

Durante el desarrollo se utilizarán respuestas simuladas (mocks) para permitir el trabajo independiente de los distintos grupos.

## 4. Tecnologías utilizadas

### Backend

- Go 1.26.5
- Huma v2.34.1
- PostgreSQL 17.11
- pgx v5.10.0
- sqlc v1.29.0
- Goose v3.24.1

### Frontend

- React 19.2.8
- TypeScript 6.0.3
- Vite 8.1.5
- Tailwind CSS 4.3.3
- Base UI 1.6.0
- TanStack Query 5.101.4
- React Hook Form 7.83.0
- MSW 2.15.0

### Infraestructura y herramientas

- Docker y Docker Compose
- Git y GitHub
- pnpm 10.13.1
- Lefthook
- GitHub Actions
- SonarQube

## 5. Arquitectura

El proyecto sigue los lineamientos de Clean Architecture establecidos en el DAS.

### Backend

La organización del backend separa las responsabilidades en las siguientes capas:

- **API / Handler:** recibe las solicitudes HTTP, valida los datos de entrada y construye las respuestas.
- **Service:** contiene las reglas de negocio y coordina las operaciones.
- **Store:** gestiona el acceso a la base de datos.
- **Repository:** contiene las consultas generadas mediante sqlc.

Flujo general:

`Handler → Service → Store → Repository → PostgreSQL`

### Frontend

El frontend utiliza microcomponentes independientes, separando:

- Vista (`.tsx`): presentación de la interfaz.
- API (`.api.ts`): comunicación con los servicios.
- Hook (`use-*.ts`): gestión del estado y operaciones del componente.

## 6. Estructura del repositorio

```text
registro-venta/
├── apps/
│   ├── api/
│   │   ├── cmd/
│   │   ├── internal/
│   │   │   ├── api/
│   │   │   ├── service/
│   │   │   ├── store/
│   │   │   └── repository/
│   │   ├── db/
│   │   │   ├── migrations/
│   │   │   └── queries/
│   │   ├── e2e/
│   │   ├── Dockerfile
│   │   └── Dockerfile.migrate
│   │
│   └── web/
│       └── src/
│           ├── componentes/
│           │   └── registro-venta/
│           └── mocks/
│
├── contracts/
│   └── openapi.yaml
├── docs/
│   └── modos-de-falla.md
├── .github/
│   └── workflows/
│       └── ci.yml
├── docker-compose.yaml
├── .env.example
├── lefthook.yml
├── pnpm-workspace.yaml
├── pnpm-lock.yaml
└── README.md
```

## 7. Configuración del entorno

El proyecto utiliza Docker para ejecutar las herramientas de desarrollo sin requerir la instalación local de Go o pnpm.

Requisitos:

- Docker.
- Docker Compose.
- Git.

### Variables de entorno

Las variables necesarias se documentan en `.env.example`.

Para preparar el archivo local:

```bash
cp .env.example .env
```

Completar los valores correspondientes antes de ejecutar los servicios.

No subir el archivo `.env` al repositorio.

## 8. Desarrollo del frontend

El frontend utiliza Node.js 22.22.0 y pnpm 10.13.1.

Para instalar las dependencias mediante Docker:

```bash
docker run --rm -it \
  -v "$PWD:/workspace" \
  -w /workspace \
  node:22.22.0-bookworm-slim \
  sh -lc "corepack enable && corepack prepare pnpm@10.13.1 --activate && pnpm install"
```

Para ejecutar el entorno de desarrollo:

```bash
docker run --rm -it \
  -p 5190:8080 \
  -v "$PWD:/workspace" \
  -w /workspace/apps/web \
  node:22.22.0-bookworm-slim \
  sh -lc "corepack enable && corepack prepare pnpm@10.13.1 --activate && pnpm dev"
```

El frontend estará disponible en:

`http://localhost:5190`

Para compilar:

```bash
pnpm build
```

Este último comando debe ejecutarse dentro de un entorno que tenga pnpm instalado.

## 9. Contratos API

El contrato de comunicación del microservicio se encuentra en:

`contracts/openapi.yaml`

Este documento define los endpoints, parámetros, esquemas de datos y respuestas de la API.

Los contratos se utilizarán como referencia para implementar los handlers y facilitar la integración con los demás microservicios.

## 10. Estado del desarrollo

El proyecto se encuentra en etapa de configuración y desarrollo inicial.

| Componente                    | Estado                      |
| ----------------------------- | --------------------------- |
| Estructura del repositorio    | En preparación              |
| Configuración del frontend    | Compilación inicial exitosa |
| Interfaz de registro de venta | En desarrollo               |
| Contrato OpenAPI              | Pendiente de completar      |
| Backend Go                    | En desarrollo               |
| Base de datos                 | Pendiente de implementar    |
| Integración con Grupo 3       | Pendiente                   |
| Integración con Grupo 8       | Pendiente                   |
| Pruebas automatizadas         | Pendientes                  |

## 11. Consideraciones

- Cada microservicio mantiene su propia base de datos.
- La comunicación entre servicios se realiza mediante APIs REST.
- Los contratos OpenAPI deben definirse antes de implementar las integraciones.
- Las operaciones que modifican datos en otros servicios deben contemplar idempotencia.
- Las dependencias y versiones deben mantenerse alineadas con las especificaciones del DAS.

---

**Grupo 9 — Registro de Venta**

Proyecto desarrollado en el contexto de Desarrollo de Aplicaciones de Software (DAS).

### Probar el protocolo individual de Stock (desarrollo)

La configuración habitual de desarrollo conserva el mock por lote. Para probar
el coordinador con el diario PostgreSQL y las rutas individuales del mock local:

```powershell
docker compose -f docker-compose.yaml -f docker-compose.dev.yaml -f docker-compose.stock-individual.dev.yaml up -d --build
powershell -ExecutionPolicy Bypass -File .\scripts\probar-venta-dev.ps1
```

Se usa `STOCK_PROTOCOLO=individual` mediante el tercer archivo. El `.env` local
no se reemplaza. Los dos primeros archivos siguen seleccionando `lote-simulado`.
No cambiar de modo o de proveedor con ventas pendientes sin reconciliarlas.
El simulador persiste su inventario y sus claves en PostgreSQL. No usarlo en
producción. La integración con Productos real y la distinción de conflictos de
Stock siguen pendientes; esta demostración no certifica la integración real.

En ambos modos de desarrollo, abre [Iniciar sesión](http://localhost:5140/sesion-dev).
El navegador pasa por el servicio local del puerto 5142 y vuelve a la aplicación.
El selector incluye el cuaderno y el lápiz de prueba al registrar o editar ventas.

### Arranque local con Identidad, Productos y Stock

Desde la carpeta `PINGESO 2`, ejecuta uno de estos scripts para crear o reutilizar
la red Docker `pingeso-integracion` y levantar Identidad (Grupo 6), Productos,
Registro-ventas y Stock:

```sh
bash ejecu-registro-ventas/scripts/levantar-integracion-local.sh
```

```powershell
powershell -ExecutionPolicy Bypass -File .\ejecu-registro-ventas\scripts\levantar-integracion-local.ps1
```

El script espera hasta que las APIs y el JWKS estén listos. Configura el emisor,
las audiencias y las redes para que Ventas y Stock validen JWT de Grupo 6. No
inicia Mailpit, así que puede ejecutarse cuando el puerto `8025` está ocupado.
Bash requiere Docker Compose y `curl`; PowerShell requiere Docker Compose.

Inicia sesión primero en Identidad en `http://localhost:5160` y luego abre
Registro-ventas en `http://localhost:5140`, usando `localhost` en ambas
direcciones para que el navegador envíe la cookie de sesión a los dos servicios.
El token debe provenir de una sesión de Grupo 6; el JWT del mock no sirve en esta
integración.

El overlay [`docker-compose.integracion-local.yaml`](docker-compose.integracion-local.yaml)
conecta Registro-ventas con Productos y Stock. El overlay
[`docker-compose.identidad-grupo6.yaml`](docker-compose.identidad-grupo6.yaml)
configura el JWKS de Grupo 6 para Ventas; `docker-compose.stock-auth-local.yaml`
configura el mismo proveedor para Stock. Los scripts esperan que los repos estén
en la misma carpeta con los nombres `ejecu-microservicio-BT-grupo6-main`,
`ejecu-productos` y `stock_pingeso`.

Desde la carpeta que contiene los tres repositorios, en una terminal POSIX:

```sh
# 1. Crear la red y levantar el catálogo de Productos.
docker compose --project-directory ejecu-productos -f ejecu-productos/docker-compose.yaml up -d --build

# 2. Preparar PostgreSQL, migraciones y mocks de Stock. El overlay conecta Stock
#    con la red de Productos; se inicia antes que Registro para crear su red.
docker compose --project-directory stock_pingeso \
  -f stock_pingeso/docker-compose.yaml \
  -f stock_pingeso/docker-compose.mocks.yaml \
  -f stock_pingeso/docker-compose.productos-real.yaml \
  --profile dev up -d --build postgres migrate seed mocks mailpit

# 3. Levantar Registro-ventas unido a las redes de ambos servicios.
docker compose --project-directory ejecu-registro-ventas \
  -f ejecu-registro-ventas/docker-compose.yaml \
  -f ejecu-registro-ventas/docker-compose.dev.yaml \
  -f ejecu-registro-ventas/docker-compose.integracion-local.yaml \
  up -d --build

# 4. Arrancar la API y web de Stock con el JWKS del mock compartido.
docker compose --project-directory stock_pingeso \
  -f stock_pingeso/docker-compose.yaml \
  -f stock_pingeso/docker-compose.mocks.yaml \
  -f stock_pingeso/docker-compose.productos-real.yaml \
  -f ejecu-registro-ventas/docker-compose.stock-auth-local.yaml \
  --profile dev up -d --build backend frontend
```

Productos incluye un producto vendible de demostración con UUID
`3fa85f64-5717-4562-b3fc-2c963f66afa6`. Para cargar saldo y comprobar una venta,
ejecuta desde PowerShell:

```powershell
cd ejecu-registro-ventas
powershell -ExecutionPolicy Bypass -File .\scripts\probar-integracion-local.ps1
```

El script carga 10 unidades en Stock, registra una venta mediante Registro-ventas,
reintenta la misma clave idempotente y consulta el saldo en Stock. La sesión de
prueba está en `http://localhost:5140/sesion-dev`. En este modo, el selector consulta
los productos vendibles de Productos y actualiza el catálogo cada 10 segundos; los
productos nuevos aparecen sin reconstruir Registro-ventas ni recargar la página.

### Editar y borrar ventas

Aplica las migraciones de Goose hasta `00004_cambios_stock.sql` antes de iniciar la API.
El listado muestra las ventas confirmadas con el permiso `ventas:consultar`.
El lápiz y la papelera requieren `ventas:operar`. Tanto `PUT` como `DELETE` en
`/api/ventas/{id}` requieren la cabecera `X-Venta-Version` con el campo `version`
devuelto por la consulta. Ante un conflicto, actualiza el listado y revisa los cambios.

El PUT recibe `{"productos":[{"producto_id":"UUID","cantidad":2}]}`.
Reemplaza el detalle, conserva los precios y costos de los productos que siguen
en la venta y consulta los de los nuevos. La edición se audita con el usuario
que la realizó. El DELETE es permanente y elimina en cascada los detalles,
la auditoría y el diario local. Solo se reserva el par vendedor y clave del
registro original para impedir que un reintento lo vuelva a crear.

En ambos modos se usa POST /api/v1/movimientos para cambiar el stock.
Se descuentan solo los aumentos y luego se devuelven las reducciones.
Al borrar se devuelve todo el detalle vigente antes de eliminar la venta.
El diario cambios_stock guarda las claves y el progreso. Si se pierde una
respuesta, el listado muestra el cambio pendiente. El mismo usuario puede
reintentarlo sin cambiar los productos. Un rechazo definitivo por falta de
stock revierte las salidas adicionales. Un 409 ambiguo queda pendiente.

En Docker local el saldo aparece sobre el formulario. Al actualizar desde
el simulador anterior, el saldo inicial de cada producto se calcula una vez
como el máximo entre cero y diez menos las unidades confirmadas. El saldo
anterior en memoria no se puede recuperar. Revisa las operaciones pendientes
antes de actualizar. Los reinicios posteriores conservan la tabla inventario_dev.
Los datos de prueba insertados directamente por SQL después de la inicialización
no pasan por Stock. Usa el formulario o la API para registrar ventas.

Para actualizar, reconstruye todos los servicios usando los mismos archivos
de Compose con los que levantaste el entorno. No borres el volumen de datos.

### Cobertura y duplicación

Ejecuta `pnpm coverage:local` desde la raíz para probar Go y la web sin Docker.
El comando conserva el perfil original de Go en `coverage.out` y prepara
`coverage-sonar.out` con rutas relativas al repositorio y una entrada por bloque.
El reporte web es `apps/web/coverage/lcov.info`.

CI también ejecuta las pruebas con PostgreSQL. Antes del análisis de SonarQube,
`node scripts/cobertura.mjs` comprueba que la cobertura combinada estimada
alcance el 60 %. Suma las líneas de Go y las líneas y ramas de LCOV.
El porcentaje oficial y la duplicación se consultan en SonarQube. Su análisis
puede identificar otras líneas ejecutables. El control de calidad del servidor
sigue activo.

Los tests se identifican por sus sufijos. Los clientes OpenAPI generados y
los tipos generados de TypeScript quedan fuera del análisis, al igual que el
repositorio SQLC y los componentes UI ya excluidos. Los adaptadores escritos
a mano, el almacenamiento, los formularios y los simuladores web se miden.
