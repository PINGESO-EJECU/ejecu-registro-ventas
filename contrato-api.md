# Contrato de API: Registro de ventas

Este documento describe la API HTTP del microservicio **Registro de ventas** para integradores externos. El servicio administra ventas; obtiene información de productos y coordina movimientos de stock mediante APIs de otros microservicios. No se debe acceder directamente a su base de datos.

La especificación OpenAPI mantenida por el proyecto está en [contracts/openapi.yaml](contracts/openapi.yaml). En desarrollo y pruebas también se publica en `GET /api/openapi` y la documentación interactiva en `/api/docs`. Estas rutas están deshabilitadas en producción.

## Cómo consumir

Use la URL base asignada al entorno; las rutas de este documento incluyen el prefijo `/api`. El servicio escucha en el puerto `8080` dentro del despliegue. Las solicitudes y respuestas de negocio usan JSON UTF-8. Envíe `Content-Type: application/json` para cuerpos JSON y use fechas ISO 8601/RFC 3339. Los identificadores son UUID; los importes son enteros en la unidad monetaria del sistema.

Todas las operaciones `/api/ventas...` requieren una sesión válida y el permiso indicado en cada endpoint. Se admite un JWT como `Authorization: Bearer <token>` o, si no se envía ese encabezado, una cookie `sesion`. En solicitudes con `Origin`, las operaciones que modifican datos verifican que coincida con el origen de frontend configurado; los `GET` no aplican esta comprobación.

### Obtener credenciales como integrador externo

Este microservicio **no ofrece un endpoint de inicio de sesión ni emite tokens**. En producción, el equipo que administra la plataforma debe entregar al integrador el mecanismo de autenticación habilitado (por ejemplo, cliente OAuth2/OIDC y su flujo), la URL del proveedor de identidad, el audience solicitado y la forma de obtener los permisos. No solicite ni comparta credenciales personales de vendedores. El flujo exacto de producción depende del proveedor de identidad y no está definido en este repositorio.

Una vez obtenido el token de ese proveedor, envíelo en cada llamada como:

```http
Authorization: Bearer <access_token>
```

El JWT debe estar firmado con una clave publicada por el JWKS configurado, usar RS256 o EdDSA, tener issuer y audience esperados, incluir exp y un sub con UUID del vendedor. El arreglo permisos contiene las autorizaciones. La aplicación integradora debe renovar el token según las instrucciones del proveedor; no debe fijar tokens en el código fuente ni registrarlos en logs.

Para habilitar una integración, solicite al operador del entorno: URL base de la API, URL y parámetros de acceso al proveedor de identidad, issuer, audience, permisos que recibirá el cliente o usuario, UUID/identidad que se usará como sub, y contactos/política de renovación y revocación. En producción, el servicio valida issuer, audience, expiración, firma, algoritmo y permiso requerido en cada solicitud.

**Solo en desarrollo local:** el simulador incluido expone GET http://localhost:5142/token, que devuelve un objeto con el campo token para pruebas manuales. El token dura una hora, representa un vendedor de prueba y tiene ambos permisos. Por ejemplo:

```bash
TOKEN=$(curl -s http://localhost:5142/token | jq -r .token)
curl "$BASE_URL/api/ventas" -H "Authorization: Bearer $TOKEN"
```

Ese endpoint y sus credenciales simuladas no son un mecanismo de autenticación para producción ni deben exponerse fuera del entorno local.

| Permiso | Acceso |
| --- | --- |
| `ventas:consultar` | Consultar una venta y listar ventas. |
| `ventas:operar` | Crear, editar o borrar ventas y consultar el precio de un producto. |

Al crear una venta, el `sub` autenticado se guarda como `vendedor_id`. Para completar un cambio pendiente, debe operar el usuario que lo inició.

## Convenciones y errores

- Los nombres JSON están en español y `snake_case`.
- La paginación usa `limite` y `desplazamiento`; el límite predeterminado es 50 y el máximo 100.
- Los productos repetidos se agrupan por `producto_id` al procesar una venta.
- Crear requiere `Idempotency-Key`. Reutilice la misma clave si el resultado de una solicitud es incierto. La clave se asocia al vendedor y al contenido: reutilizarla con datos distintos produce `409`.
- Editar y borrar requieren `X-Venta-Version`, obtenido del campo `version` de la venta consultada. Si la venta cambió desde la lectura, se responde `409`; consulte de nuevo antes de reintentar.
- Las respuestas de error usan `application/problem+json` con `type`, `title`, `status` y, cuando corresponde, `detail` y `errors`. No base la lógica de negocio en el texto de `detail`.
- `X-Request-Id` sirve para correlación. El consumidor puede enviarlo (máximo 128 caracteres); si falta o excede ese largo, el servicio genera uno. La respuesta incluye el identificador efectivo.

| Estado | Significado |
| --- | --- |
| `200` | Consulta o edición completada. |
| `201` | Venta creada y confirmada. |
| `204` | Venta borrada; no hay cuerpo. |
| `401` | Falta una sesión válida o el token no cumple los requisitos. |
| `403` | Origen o permiso no autorizado. |
| `404` | Venta o producto inexistente. |
| `409` | Conflicto de idempotencia, versión, estado o stock insuficiente. |
| `422` | Parámetros o contenido semánticamente inválidos. |
| `500` | Error interno. |
| `503` | Dependencia externa no disponible. |

## Endpoints

### `POST /api/ventas` — Crear una venta

**Permiso:** `ventas:operar`. Requiere `Authorization` o cookie `sesion`, `Idempotency-Key` (1–128 caracteres) y `Content-Type: application/json`.

```json
{
  "medio_pago": "debito",
  "productos": [
    { "producto_id": "a1b2c3d4-e5f6-4789-8123-123456789abc", "cantidad": 2 }
  ]
}
```

`medio_pago` acepta `efectivo`, `debito`, `credito` o `transferencia`. `productos` contiene de 1 a 100 elementos. Cada cantidad es un entero entre 1 y 1.000.000; también se valida ese máximo al agrupar productos repetidos.

**Respuesta `201`:** objeto `Venta` con precios y costos capturados, total y estado. Si Stock rechaza la operación, responde `409` y la venta queda rechazada. Si una dependencia no está disponible (`503`), reintente con la misma clave para evitar duplicar la venta.

### `GET /api/ventas` — Listar ventas

**Permiso:** `ventas:consultar`. Parámetros de query: `limite` entero 1–100 (predeterminado 50); `desplazamiento` entero ≥ 0 (predeterminado 0).

Ejemplo: `GET /api/ventas?limite=20&desplazamiento=0`.

**Respuesta `200`:** arreglo JSON de objetos `Venta`, posiblemente vacío.

### `GET /api/ventas/{id}` — Consultar una venta

**Permiso:** `ventas:consultar`. Parámetro path `id`: UUID de la venta.

**Respuesta `200`:** objeto `Venta`; `404` si no existe.

### `GET /api/ventas/productos/{id}` — Consultar precio de producto

**Permiso:** `ventas:operar`. Parámetro path `id`: UUID del producto.

**Respuesta `200`:** `{ "nombre": "...", "precio_venta": 1234 }`. El precio se consulta al microservicio Productos y se devuelve solo si el producto es vendible. Puede responder `404` si no existe, `422` si no es vendible o sus datos no son válidos, y `503` si Productos no está disponible.

### `PUT /api/ventas/{id}` — Editar productos de una venta

**Permiso:** `ventas:operar`. Parámetro path `id`: UUID de la venta. Requiere `X-Venta-Version` con el valor del campo `version` obtenido al consultar la venta y `Content-Type: application/json`.

```json
{
  "productos": [
    { "producto_id": "a1b2c3d4-e5f6-4789-8123-123456789abc", "cantidad": 3 }
  ]
}
```

Debe incluir de 1 a 100 productos, con cantidades de 1 a 1.000.000. **Respuesta `200`:** objeto `Venta` actualizado. `409` si la versión quedó obsoleta, la venta no está confirmada o hay otro cambio pendiente; `404` si no existe; `503` si falla una dependencia.

### `DELETE /api/ventas/{id}` — Borrar una venta

**Permiso:** `ventas:operar`. Parámetro path `id`: UUID de la venta. Requiere `X-Venta-Version` con la versión consultada.

**Respuesta `204`:** sin cuerpo. `409` si la versión quedó obsoleta, la venta no se puede borrar en su estado actual o hay un cambio pendiente; `404` si no existe; `503` si falla una dependencia.

## Esquemas de respuesta

### `Venta`

| Campo | Tipo | Descripción |
| --- | --- | --- |
| `version` | string | Valor que se envía como `X-Venta-Version` al editar o borrar. |
| `id` | UUID | Identificador de la venta. |
| `vendedor_id` | UUID | Sujeto (`sub`) autenticado que creó la venta. |
| `fecha` | fecha y hora | Instante de registro. |
| `medio_pago` | string | Medio de pago informado. |
| `estado` | string | Estado actual, por ejemplo `confirmada` o `rechazada`. |
| `total` | entero | Total de la venta. |
| `detalles` | arreglo | Líneas con datos del producto capturados al registrar o actualizar. |
| `cambio_pendiente` | objeto, opcional | Operación de cambio pendiente, si existe. |

Cada elemento de `detalles` contiene `producto_id`, `nombre`, `cantidad`, `precio_unitario`, `costo_unitario` y `subtotal`. `cambio_pendiente`, si está presente, contiene `usuario`, `borrar` y `productos` del cambio en curso.

## Salud y disponibilidad

Estas rutas de infraestructura no requieren JWT:

| Método y ruta | Respuesta |
| --- | --- |
| `GET /healthz` | `200` si el proceso HTTP está vivo. |
| `GET /readyz` | `200` si la base de datos responde; `503` en caso contrario. |

## Ejemplo de llamada

```bash
curl -X POST "$BASE_URL/api/ventas" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Idempotency-Key: compra-2026-0001" \
  -H "X-Request-Id: integracion-0001" \
  -d '{"medio_pago":"debito","productos":[{"producto_id":"a1b2c3d4-e5f6-4789-8123-123456789abc","cantidad":2}]}'
```

Reemplace `BASE_URL`, `TOKEN` y el UUID de producto por los valores entregados para el entorno y la integración.
