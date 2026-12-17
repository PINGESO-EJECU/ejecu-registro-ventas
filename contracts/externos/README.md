# Contratos de desarrollo

[Productos](productos.yaml) y [Stock](stock.yaml) describen las rutas que implementa el
[simulador](../../dev/mocks/main.go). El backend usa los clientes Go generados con
oapi-codegen v2.8.2. Para regenerarlos, ejecutar `make clientes` desde la raíz.

Identidad se simula con un JWKS en `/jwks` y tokens de desarrollo en `/token`.
La API valida la firma, el emisor, la audiencia y la caducidad con JWT y keyfunc.
El adaptador reenvía el token como Bearer y mantiene la clave de idempotencia al
descontar stock. Los tres equipos proveedores todavía deben entregar sus contratos
y confirmar la autenticación y la operación de reversa.

## Stock oficial (Grupo 8)

`stock-oficial.yaml` se copia íntegramente desde `PINGESO-EJECU/stock_pingeso`
(`contracts/openapi.yaml`) y su revisión se registra en `stock-oficial.origen.txt`.
Se conserva `stock.yaml` para la simulación por lote. El cliente separado se
regenera con `make cliente-stock-oficial` (o el comando oapi-codegen equivalente).
El adaptador `StockMovimientos` usa el POST de movimientos individuales con JWT
Bearer, correlación e idempotencia. Todavía no se selecciona en el arranque.

## Productos oficial (Grupo 3)

`productos-oficial.yaml` es la copia del contrato de `ejecu-productos` (rama `main`).
`GET /api/productos/{id}` incluye `precio_venta` (nullable cuando no tiene precio),
`costo_unitario` y `permite_venta`. Ventas usa `precio_venta` como precio base y
guarda el valor aplicado en `precio_unitario` dentro del detalle histórico. El
adaptador oficial está conectado en el arranque; rechaza productos inactivos,
no vendibles o sin un precio positivo.
