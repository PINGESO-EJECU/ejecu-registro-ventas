$ErrorActionPreference = 'Stop'

$ventasDir = Split-Path -Parent $PSScriptRoot
$workspaceDir = Split-Path -Parent $ventasDir
$identidadDir = Join-Path $workspaceDir 'ejecu-microservicio-BT-grupo6-main'
$productosDir = Join-Path $workspaceDir 'ejecu-productos'
$stockDir = Join-Path $workspaceDir 'stock_pingeso'
Push-Location $workspaceDir

function Invoke-Compose([string]$ProjectDirectory, [string[]]$Arguments) {
    & docker compose --project-directory $ProjectDirectory @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw "Falló docker compose en $ProjectDirectory ($($Arguments -join ' '))"
    }
}

function Wait-HttpOk([string]$Url, [string]$Nombre) {
    Write-Host "Esperando $Nombre..."
    for ($i = 0; $i -lt 60; $i++) {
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

function Wait-IdentityNetworkAlias {
    $format = '{{range $name, $network := .NetworkSettings.Networks}}{{if eq $name "pingeso-integracion"}}{{$network.Aliases}}{{end}}{{end}}'
    Write-Host 'Esperando el alias Docker identidad en pingeso-integracion...'
    for ($i = 0; $i -lt 30; $i++) {
        $aliases = & docker inspect --format $format 'base-tecnica-backend-1' 2>$null
        if ($LASTEXITCODE -eq 0 -and ($aliases -join ' ') -match '\bidentidad\b') {
            Write-Host '  alias identidad listo'
            return
        }
        Start-Sleep -Seconds 2
    }
    throw 'El backend de Grupo 6 no quedó conectado a pingeso-integracion con el alias identidad.'
}

try {
    if (-not (Test-Path (Join-Path $identidadDir '.env'))) {
        Copy-Item -LiteralPath (Join-Path $identidadDir '.env.example') -Destination (Join-Path $identidadDir '.env')
        Write-Host 'Se creó el .env local de Grupo 6 desde .env.example.'
    }
    $identidadEnv = Join-Path $identidadDir '.env'
    $identidadEnvText = [System.IO.File]::ReadAllText($identidadEnv)
    if ($identidadEnvText -match '(?m)^JWT_AUDIENCES=') {
        $identidadEnvText = [regex]::Replace(
            $identidadEnvText,
            '(?m)^JWT_AUDIENCES=.*$',
            'JWT_AUDIENCES=catalogo,stock,registro-ventas'
        )
    }
    else {
        $identidadEnvText = $identidadEnvText.TrimEnd() + "`nJWT_AUDIENCES=catalogo,stock,registro-ventas`n"
    }
    [System.IO.File]::WriteAllText($identidadEnv, $identidadEnvText, [System.Text.UTF8Encoding]::new($false))

    & docker network inspect pingeso-integracion *> $null
    if ($LASTEXITCODE -ne 0) {
        & docker network create pingeso-integracion | Out-Null
        if ($LASTEXITCODE -ne 0) { throw 'No se pudo crear la red Docker pingeso-integracion.' }
    }

    Write-Host "`n[1/5] Levantando Identidad (Grupo 6) y su JWKS..."
    Invoke-Compose $identidadDir @(
        '-f', (Join-Path $identidadDir 'docker-compose.yaml'),
        '-f', (Join-Path $identidadDir 'docker-compose.integracion.yaml'),
        '--profile', 'dev', 'up', '-d', '--build',
        'postgres', 'migrate', 'seed'
    )
    Invoke-Compose $identidadDir @(
        '-f', (Join-Path $identidadDir 'docker-compose.yaml'),
        '-f', (Join-Path $identidadDir 'docker-compose.integracion.yaml'),
        '--profile', 'dev', 'up', '-d', '--build', '--force-recreate',
        'backend', 'frontend'
    )
    Wait-HttpOk 'http://localhost:5161/healthz' 'API de Identidad'
    Wait-HttpOk 'http://localhost:5161/.well-known/jwks.json' 'JWKS de Grupo 6'
    Wait-IdentityNetworkAlias

    Write-Host "`n[2/5] Levantando Productos..."
    Invoke-Compose $productosDir @(
        '-f', (Join-Path $productosDir 'docker-compose.yaml'),
        'up', '-d', '--build'
    )

    Write-Host "`n[3/5] Preparando PostgreSQL, migraciones y datos de Stock..."
    Invoke-Compose $stockDir @(
        '-f', (Join-Path $stockDir 'docker-compose.yaml'),
        '-f', (Join-Path $stockDir 'docker-compose.productos-real.yaml'),
        '--profile', 'dev', 'up', '-d', '--build',
        'postgres', 'migrate', 'seed'
    )

    Write-Host "`n[4/5] Levantando Stock con el JWKS de Grupo 6..."
    Invoke-Compose $stockDir @(
        '-f', (Join-Path $stockDir 'docker-compose.yaml'),
        '-f', (Join-Path $stockDir 'docker-compose.productos-real.yaml'),
        '-f', (Join-Path $ventasDir 'docker-compose.stock-auth-local.yaml'),
        '--profile', 'dev', 'up', '-d', '--build', 'backend', 'frontend'
    )
    Wait-HttpOk 'http://localhost:5121/readyz' 'API de Stock'
    Wait-HttpOk 'http://localhost:5131/api/productos?permite_venta=true' 'API de Productos'

    Write-Host "`n[5/5] Levantando Registro-ventas después de sus dependencias..."
    Invoke-Compose $ventasDir @(
        '-f', (Join-Path $ventasDir 'docker-compose.yaml'),
        '-f', (Join-Path $ventasDir 'docker-compose.integracion-local.yaml'),
        '-f', (Join-Path $ventasDir 'docker-compose.identidad-grupo6.yaml'),
        'up', '-d', '--build', '--force-recreate', 'backend'
    )
    Wait-HttpOk 'http://localhost:5191/readyz' 'Registro-ventas'

    Write-Host "`nIntegración local levantada."
    Write-Host 'Identidad:       http://localhost:5160'
    Write-Host 'Registro-ventas: http://localhost:5190'
    Write-Host 'Productos API:   http://localhost:5131'
    Write-Host 'Stock API:       http://localhost:5121'
    Write-Host 'Inicia sesión en Identidad y luego abre Registro-ventas con el mismo host (localhost).'
    Write-Host 'JWT_AUDIENCES en el .env de Grupo 6 quedó en catalogo,stock,registro-ventas; vuelve a iniciar sesión tras levantar.'
    Write-Host 'Mailpit no se inicia; no es necesario para JWT y su puerto 8025 puede estar ocupado.'
}
finally {
    Pop-Location
}
