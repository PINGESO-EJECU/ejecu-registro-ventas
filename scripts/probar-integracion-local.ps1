$ErrorActionPreference = 'Stop'

$productoId = '3fa85f64-5717-4562-b3fc-2c963f66afa6'
$token = (Invoke-RestMethod 'http://localhost:5142/token').token
$stockHeaders = @{
    Authorization = "Bearer $token"
    'Idempotency-Key' = [guid]::NewGuid().ToString()
    'X-Request-Id' = [guid]::NewGuid().ToString()
}

# Stock usa su propia base. Carga saldo para el producto que entrega Productos.
$entrada = @{
    producto_id = $productoId
    tipo = 'entrada'
    cantidad = 10
    motivo = 'Preparación de prueba local'
    referencia = 'registro-ventas-local'
} | ConvertTo-Json
Invoke-RestMethod 'http://localhost:5121/api/v1/movimientos' `
    -Method Post -Headers $stockHeaders -ContentType 'application/json' -Body $entrada | Out-Null

$claveVenta = [guid]::NewGuid().ToString()
$headersVenta = @{
    Authorization = "Bearer $token"
    'Idempotency-Key' = $claveVenta
}
$bodyVenta = @{
    medio_pago = 'debito'
    productos = @(@{ producto_id = $productoId; cantidad = 2 })
} | ConvertTo-Json -Depth 5

$venta = Invoke-RestMethod 'http://localhost:5141/api/ventas' `
    -Method Post -Headers $headersVenta -ContentType 'application/json' -Body $bodyVenta
$reintento = Invoke-RestMethod 'http://localhost:5141/api/ventas' `
    -Method Post -Headers $headersVenta -ContentType 'application/json' -Body $bodyVenta
$consulta = Invoke-RestMethod "http://localhost:5141/api/ventas/$($venta.id)" `
    -Headers @{ Authorization = "Bearer $token" }
$existencia = Invoke-RestMethod "http://localhost:5121/api/v1/existencias/$productoId" `
    -Headers @{ Authorization = "Bearer $token" }

if ($venta.estado -ne 'confirmada' -or $venta.total -ne 31980 -or
    $reintento.id -ne $venta.id -or $consulta.id -ne $venta.id -or
    $existencia.cantidad -lt 8) {
    throw 'La integración Productos → Registro-ventas → Stock no pasó la comprobación.'
}

[pscustomobject]@{
    Producto = $productoId
    EstadoVenta = $venta.estado
    Total = $venta.total
    VentaRepetidaSinDuplicar = ($reintento.id -eq $venta.id)
    SaldoStockLuegoDeVenta = $existencia.cantidad
}
