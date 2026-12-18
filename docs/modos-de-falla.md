# Modos de falla — Grupo 9

| Falla                              | Protección                                     | Verificación pendiente   |
| ---------------------------------- | ---------------------------------------------- | ------------------------ |
| Cantidades inválidas               | Huma, service, CHECK                           | E2E 422                  |
| Precio alterado por cliente        | Fuente Productos                               | E2E total real           |
| Duplicación                        | UNIQUE vendedor/clave y clave estable en Stock | E2E concurrencia         |
| Misma clave, cuerpo distinto       | Huella canónica                                | E2E 409                  |
| Stock insuficiente                 | Operación atómica externa                      | E2E 409                  |
| Caída de Stock o respuesta perdida | Estado pendiente y reintento misma clave       | E2E 503 y reconciliación |
| Falla local después de descuento   | Reintento idempotente                          | E2E falla intermedia     |
| JWT inválido o permisos faltantes  | JWKS y permisos                                | E2E 401/403              |
| Desbordamiento                     | Validación entera                              | E2E extremos             |
| Caída de base                      | readyz                                         | E2E 503                  |

Pendiente: reconciliación automática, reversa acordada, matriz de roles oficial, pruebas E2E reales y golden. Verificar retirando deliberadamente cada protección.

## Refinamiento del Grupo 9: validación de respuestas y reintentos

| Falla                                                                            | Protección                                                                                                | Verificación                                                                     |
| -------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------- |
| Productos omite precio, costo o disponibilidad                                   | El adaptador rechaza la respuesta como dependencia no disponible; no interpreta campos ausentes como cero | `TestObtenerProducto`                                                            |
| Primera solicitud rechazada por datos, producto inexistente o stock insuficiente | El formulario permite corregir y genera una nueva clave al enviar de nuevo                                | Pruebas de clasificación HTTP en Vitest; comprobar interacción en navegador      |
| Respuesta incierta o perdida                                                     | La interfaz conserva copia de los datos y la clave; reintenta sin leer campos deshabilitados              | Pruebas de error HTTP/red y simulación de reintento                              |
| Rechazo después de un intento incierto                                           | La interfaz no libera automáticamente la operación anterior                                               | Pruebas de clasificación; falta reconciliación por clave tras recargar la página |

Estos cambios preservan los contratos simulados existentes. No constituyen aún la
integración con las API oficiales de Productos y Stock. El origen del precio de
venta y la reconciliación/compensación de movimientos individuales quedan pendientes.

## Movimientos individuales de Stock (preparación para integración)

El contrato oficial del Grupo 8 registra cada salida por producto y define la
reversa como operación inversa con otra clave y referencia al movimiento original.
El coordinador de dominio `CoordinadorStock` prepara ese flujo sin acoplarse a HTTP
ni a SQL. Todavía no está conectado a la API activa: el adaptador oficial y el diario
PostgreSQL son requisitos para activarlo. El simulador por lote sigue operativo.

| Falla                                             | Protección del coordinador                                                                     | Prueba de dominio                         |
| ------------------------------------------------- | ---------------------------------------------------------------------------------------------- | ----------------------------------------- |
| Reintento tras completar todas las salidas        | No volver a solicitar salidas registradas como aplicadas                                       | `TestMovimientosConfirmaSinDuplicar`      |
| Rechazo definitivo tras descuentos parciales      | Registrar rechazo antes de compensar, invertir movimientos en orden inverso con claves propias | `TestMovimientosCompensaFalloParcial`     |
| Respuesta de salida perdida                       | Registrar intención antes del envío; recuperar con la misma clave                              | `TestMovimientosRecuperaSalidaPerdida`    |
| Respuesta de reversa perdida                      | Registrar intención de reversa; reintentar con la misma clave y referencia original            | `TestMovimientosRecuperaReversaPerdida`   |
| Fallo al registrar localmente una salida aplicada | Conservar intención y recuperar el identificador con la misma clave                            | `TestMovimientosFallaGuardandoSalida`     |
| Rechazo tras un resultado incierto                | No asumir que la salida nunca ocurrió ni declarar rechazo de la venta                          | `TestMovimientosRechazoTrasIncertidumbre` |
| Diario incompatible con los detalles de venta     | Detener el flujo antes de llamar a Stock                                                       | `TestMovimientosDiarioInconsistente`      |

El diario real deberá guardar cada transición en PostgreSQL y excluir operaciones
concurrentes sobre la misma venta entre instancias, sin revertir las transiciones
ya confirmadas. La recuperación ante incertidumbre que no pueda resolverse con
la misma clave requiere reconciliación; no se liberará la venta como rechazada
mientras quede una salida sin resultado conocido. Se verificarán estos casos con
el adaptador oficial y pruebas E2E antes de habilitarlo.

### Diario persistente de movimientos individuales

| Falla                                                            | Protección                                                                                                                                                   | Verificación                                                                                           |
| ---------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------ |
| Pérdida del proceso después de iniciar una salida                | La migración 00002 incorpora el diario propio por venta y producto; cada transición se confirma independientemente en PostgreSQL.                            | `TestDiarioStockPostgreSQL` recupera el estado `enviando` desde otra instancia después de un error.    |
| Dos instancias intentan operar la misma venta                    | Bloqueo asesor de sesión PostgreSQL, sin espera y con conexión exclusiva; se descarta la conexión si no se confirma el desbloqueo.                           | El E2E intenta adquirir el mismo bloqueo desde otro pool y exige rechazo.                              |
| Una transición inválida modifica el diario                       | Las consultas sqlc comprueban transición, cantidad e identificador original; la tabla exige consistencia entre estado e identificador.                       | El E2E rechaza una salida aplicada sin estado previo `enviando` y un cambio de identificador original. |
| Cambio de protocolo con ventas pendientes del adaptador por lote | No se rellenan ventas antiguas. El diario se crea dentro de la misma transacción de una venta nueva únicamente cuando se habilita `MovimientosIndividuales`. | El E2E verifica que una venta creada sin esa opción no se puede procesar con el coordinador.           |

Este paso aún no activa el coordinador en `cmd/api`. Al conectarlo se debe impedir cambiar de protocolo para operaciones pendientes, y reconciliar las ventas anteriores sin emitir nuevas salidas a ciegas. Ejecutar `pnpm generate` para regenerar el repositorio sqlc y versionar su salida junto con las consultas y la migración.

### Adaptador de movimientos individuales (contrato del Grupo 8)

| Falla                                                                            | Protección                                                                                                        | Verificación                            |
| -------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- | --------------------------------------- |
| Reintento de salida o compensación                                               | Conservar la clave por producto y enviar referencia a la venta o al movimiento original; no seguir redirecciones. | `TestStockOficialSalidaYReversa`        |
| HTTP 409 sin discriminador inequívoco, otros errores HTTP o respuesta incompleta | Devolver `ErrExterno`; no asumir que una salida no ocurrió.                                                       | `TestStockOficialRespuestasInciertas`   |
| Respuesta 201 incompatible con la solicitud                                      | Validar identificador, producto, tipo, cantidad, referencia y cambio de saldo.                                    | `TestStockOficialValidaRespuesta`       |
| Datos locales inválidos                                                          | Rechazar antes de llamar al proveedor.                                                                            | `TestStockOficialNoEnviaDatosInvalidos` |

El contrato publicado documenta 409 para conflictos de idempotencia y falta de
stock, pero no define un código de error distinto y estable. Por ello este
adaptador no devuelve todavía `ErrStock`: se debe acordar un discriminador con
Grupo 8 y probar el rechazo definitivo y la compensación antes de activar el
coordinador. También se requiere identidad con permiso `stock:operar` y una
estrategia que impida alternar protocolos sobre ventas pendientes. No se
consulta la base de datos del proveedor.

### Activación experimental del protocolo individual de Stock

- **Cambio de protocolo con una venta pendiente:** el modo individual exige el diario creado junto a la venta; el modo por lote rechaza ventas con filas del diario. No se reenvían movimientos al otro protocolo. `TestVentaStockIndividualE2E` comprueba ambos sentidos.
- **Salida aplicada con respuesta perdida:** el diario conserva `enviando` y se reenvía la misma clave al mismo proveedor. La venta no se confirma hasta recuperar la respuesta válida. La prueba anterior ejecuta el flujo HTTP con PostgreSQL y una API de Stock de prueba.
- **Conflicto HTTP 409 ambiguo:** el adaptador conserva la venta pendiente; no ejecuta compensaciones sin certeza de rechazo definitivo. Falta acordar con Stock la distinción de errores y el alcance de su idempotencia. No se considera una integración productiva completa.
- **Reinicio del simulador:** ambos modos locales guardan saldos y claves en PostgreSQL. No reutilizar operaciones pendientes contra otro proveedor. La recuperación durable requiere idempotencia durable del proveedor real.

El modo `lote-simulado` está permitido exclusivamente en dev/test; el modo `individual` es explícito. No cambiar `STOCK_URL` ni de entorno mientras existan operaciones pendientes: el diario identifica el protocolo, no la instancia del proveedor. El precio sigue proviniendo del contrato provisional de Productos; no usar el costo como precio ni desplegar como integración final.

### Selección de productos en el microcomponente de ventas

- La aplicación anfitriona proporciona `productos` por props. La lista de demostración de MSW se carga únicamente con Vite en desarrollo y no constituye una fuente real de productos ni precios. Sin props se conserva el ingreso manual compatible con el contrato existente.
- Se muestra un total orientativo calculado en enteros; una selección inexistente, un precio ausente, una cantidad inválida o un cálculo fuera de la precisión segura impiden enviar el formulario en modo selector. El backend sigue siendo responsable de validar el producto y calcular el importe definitivo. `resumen-venta.test.ts` verifica estos casos.
- MSW permite dos productos, valida todo el pedido antes de modificar saldos y conserva las claves de idempotencia ante un cambio de orden de las líneas. `registro-venta.test.ts` comprueba ventas de varios productos y rechazo sin descuento parcial. No sustituye las pruebas del coordinador real.
- Tras confirmar una venta, el formulario queda bloqueado hasta pulsar "Registrar otra venta". Un resultado incierto conserva el reintento de la misma operación.

La integración real sigue pendiente de acordar de dónde proviene el precio de venta: el contrato de Productos contiene `costo_unitario`, pero no el precio comercial. No se utiliza el costo como precio.

### Demostración de ventas múltiples en Docker

La configuración `docker-compose.dev.yaml` habilita en ambos modos de Stock el selector de dos productos de prueba durante la compilación de la app local. No habilita MSW en la imagen: la venta llega a Go y se persiste en PostgreSQL. Los precios del selector son de demostración, no una fuente comercial ni una regla de negocio. El build normal no activa el selector de demo.

El simulador mantiene un saldo independiente por producto, valida todo el lote antes de descontarlo y conserva la identidad de cada movimiento individual. `scripts/probar-venta-multiple-dev.ps1` comprueba dos líneas, total de 4500 pesos, consulta posterior e idempotencia mediante los saldos individuales. El simulador es exclusivo de desarrollo. Las ediciones y eliminaciones usan movimientos individuales, con claves persistidas en cambios_stock. Las devoluciones parciales referencian la venta y las compensaciones referencian la salida que se revierte. El simulador identifica los rechazos definitivos de una edición con el código stock_insuficiente. Ante un conflicto ambiguo del proveedor real, se requiere reconciliación.

## Ficha oficial sin precio comercial

El costo de Productos no es el precio de venta. La composición `ProductosConPrecio`
rechaza fichas inactivas o no vendibles antes de consultar el precio; si el precio
no está disponible o es negativo, no entrega un producto vendible. El adaptador
verifica identidad, SKU, nombre y presencia de los campos de costo y disponibilidad.
Las pruebas `TestProductosOficial` y `TestProductosConPrecio` cubren estas protecciones.
La composición queda separada del arranque hasta acordar el proveedor de precios.
