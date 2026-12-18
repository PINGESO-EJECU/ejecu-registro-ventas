$ErrorActionPreference = 'Stop'

$registroDir = Split-Path -Parent $PSScriptRoot
$workspaceDir = Split-Path -Parent $registroDir
Push-Location $workspaceDir

function Invoke-Compose([string[]]$ComposeArgs) {
    & docker compose @ComposeArgs
    if ($LASTEXITCODE -ne 0) {
        throw "Falló docker compose $($ComposeArgs -join ' ')"
    }
}

function Wait-HttpOk([string]$Url, [string]$Nombre) {
    Write-Host "Esperando $Nombre..."
    for ($i = 0; $i -lt 45; $i++) {
        try {
            Invoke-WebRequest -Uri $Url -UseBasicParsing -TimeoutSec 3 | Out-Null
            Write-Host "  $Nombre listo"
            return
        }
        catch {
            Start-Sleep -Seconds 2
        }
    }
    throw "Tiempo agotado esperando $Nombre en $Url"
}

try {
    Write-Host "`n[1/5] Levantando Productos..."
    Invoke-Compose @(
        '--project-directory', 'ejecu-productos',
        '-f', 'ejecu-productos/docker-compose.yaml',
        'up', '-d', '--build'
    )

    Write-Host "`n[2/5] Preparando PostgreSQL, migraciones y red de Stock..."
    Invoke-Compose @(
        '--project-directory', 'stock_pingeso',
        '-f', 'stock_pingeso/docker-compose.yaml',
        '-f', 'stock_pingeso/docker-compose.mocks.yaml',
        '-f', 'stock_pingeso/docker-compose.productos-real.yaml',
        '--profile', 'dev', 'up', '-d', '--build',
        'postgres', 'migrate', 'seed', 'mocks', 'mailpit'
    )

    Write-Host "`n[3/5] Levantando Registro-ventas con la conexión integrada..."
    Invoke-Compose @(
        '--project-directory', 'ejecu-registro-ventas',
        '-f', 'ejecu-registro-ventas/docker-compose.yaml',
        '-f', 'ejecu-registro-ventas/docker-compose.dev.yaml',
        '-f', 'ejecu-registro-ventas/docker-compose.integracion-local.yaml',
        'up', '-d', '--build'
    )

    Wait-HttpOk 'http://localhost:5142/healthz' 'mock de sesión de Registro-ventas'
    Wait-HttpOk 'http://localhost:5141/readyz' 'Registro-ventas y su base de datos'

    Write-Host "`n[4/5] Levantando API y web de Stock con el JWKS compartido..."
    Invoke-Compose @(
        '--project-directory', 'stock_pingeso',
        '-f', 'stock_pingeso/docker-compose.yaml',
        '-f', 'stock_pingeso/docker-compose.mocks.yaml',
        '-f', 'stock_pingeso/docker-compose.productos-real.yaml',
        '-f', 'ejecu-registro-ventas/docker-compose.stock-auth-local.yaml',
        '--profile', 'dev', 'up', '-d', '--build', 'backend', 'frontend'
    )

    Wait-HttpOk 'http://localhost:5121/readyz' 'Stock y su base de datos'
    Wait-HttpOk 'http://localhost:5131/api/productos?permite_venta=true' 'API de Productos'

    Write-Host "`n[5/5] Creando un producto y cargando 10 unidades en Stock..."
    $token = (Invoke-RestMethod 'http://localhost:5142/token').token
    $nombre = "Producto de prueba $(Get-Date -Format 'yyyyMMdd-HHmmss')"
    $productoBody = @{
        departamento_id = '1b4e28ba-2fa1-11d2-883f-0016d3cca427'
        nombre = $nombre
        categoria_ids = @('7c9e6679-7425-40de-944b-e07fc1f90ae7')
        costo_unitario = 2000
        precio_venta = 3500
        tipo_impuesto = 'IVA'
        permite_venta = $true
    } | ConvertTo-Json -Depth 5

    $producto = Invoke-RestMethod 'http://localhost:5131/api/productos' `
        -Method Post -ContentType 'application/json' -Body $productoBody
    $productoId = $producto.id
    if (-not $productoId) { throw 'Productos no devolvió el ID del producto creado.' }

    $headersStock = @{
        Authorization = "Bearer $token"
        'Idempotency-Key' = [Guid]::NewGuid().ToString()
        'X-Request-Id' = [Guid]::NewGuid().ToString()
    }
    $stockBody = @{
        producto_id = $productoId
        tipo = 'entrada'
        cantidad = 10
        motivo = 'Carga para prueba de venta'
        referencia = 'prueba-local'
    } | ConvertTo-Json
    Invoke-RestMethod 'http://localhost:5121/api/v1/movimientos' `
        -Method Post -Headers $headersStock -ContentType 'application/json' -Body $stockBody | Out-Null

    $catalogo = Invoke-RestMethod 'http://localhost:5141/api/catalogo/productos' `
        -Headers @{ Authorization = "Bearer $token" }
    if (-not ($catalogo | Where-Object { $_.id -eq $productoId })) {
        throw 'El producto se creó, pero aún no aparece en el catálogo de Registro-ventas.'
    }

    Write-Host "`nListo para probar en http://localhost:5140/sesion-dev"
    Write-Host "Producto: $nombre ($productoId)"
    Write-Host 'Stock cargado: 10 unidades'
}
finally {
    Pop-Location
}
