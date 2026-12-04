$ErrorActionPreference = 'Stop'
$api = 'http://localhost:5141'
$mock = 'http://localhost:5142'
$cuaderno = '33333333-3333-4333-8333-333333333333'
$lapiz = '44444444-4444-4444-8444-444444444444'
function Saldo($id) {
    (Invoke-RestMethod "${mock}/inventario-dev?producto_id=${id}").cantidad
}
$token = (Invoke-RestMethod "$mock/token").token
$antesC = Saldo $cuaderno
$antesL = Saldo $lapiz
if ($antesC -lt 2 -or $antesL -lt 3) { throw 'Inventario de demostracion insuficiente.' }
$headers = @{ Authorization = "Bearer $token"; 'Idempotency-Key' = [guid]::NewGuid().ToString() }
$body = @{ medio_pago = 'debito'; productos = @(@{ producto_id = $cuaderno; cantidad = 2 }, @{ producto_id = $lapiz; cantidad = 3 }) } | ConvertTo-Json -Depth 5
$venta = Invoke-RestMethod "$api/api/ventas" -Method Post -Headers $headers -ContentType 'application/json' -Body $body
$repetida = Invoke-RestMethod "$api/api/ventas" -Method Post -Headers $headers -ContentType 'application/json' -Body $body
$consulta = Invoke-RestMethod "$api/api/ventas/$($venta.id)" -Headers @{ Authorization = "Bearer $token" }
$despuesC = Saldo $cuaderno
$despuesL = Saldo $lapiz
if ($venta.estado -ne 'confirmada' -or $venta.total -ne 4500 -or $venta.id -ne $repetida.id -or $consulta.id -ne $venta.id -or $consulta.estado -ne 'confirmada' -or $consulta.total -ne 4500 -or @($consulta.detalles).Count -ne 2 -or ($antesC - $despuesC) -ne 2 -or ($antesL - $despuesL) -ne 3) { throw 'Fallo la venta multiple o el reintento.' }
$detalleC = @($consulta.detalles | Where-Object { $_.producto_id -eq $cuaderno })
$detalleL = @($consulta.detalles | Where-Object { $_.producto_id -eq $lapiz })
if ($detalleC.Count -ne 1 -or $detalleL.Count -ne 1 -or $detalleC[0].cantidad -ne 2 -or $detalleL[0].cantidad -ne 3 -or $detalleC[0].subtotal -ne 3000 -or $detalleL[0].subtotal -ne 1500) { throw 'Detalle incorrecto.' }
[pscustomobject]@{ VentaID = $venta.id; Estado = $venta.estado; Total = $venta.total; CuadernosAntes = $antesC; CuadernosDespues = $despuesC; LapicesAntes = $antesL; LapicesDespues = $despuesL; ReintentoMismaVenta = $true; ConsultaCorrecta = $true }
