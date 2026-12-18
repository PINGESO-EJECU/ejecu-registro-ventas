package main

import (
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"registro-ventas/internal/clientes"
	"registro-ventas/internal/service"
	"registro-ventas/internal/store"
)

// En dev/test se conserva el modo histórico. Fuera de esos ambientes no
// se permite utilizar el protocolo simulado por lote.
func protocoloStock(env, protocolo string) (bool, error) {
	if protocolo == "individual" {
		return true, nil
	}
	if (env == "dev" || env == "test") && (protocolo == "" || protocolo == "lote-simulado") {
		return false, nil
	}
	return false, errors.New("STOCK_PROTOCOLO invalido")
}

func nuevoServicio(db *pgxpool.Pool, productosURL, stockURL, env, protocolo string) (service.Servicio, error) {
	individual, err := protocoloStock(env, protocolo)
	if err != nil {
		return service.Servicio{}, err
	}
	movimientos := clientes.NuevoStockMovimientos(stockURL)
	datos := store.Store{Ajustes: movimientos, Pool: db, MovimientosIndividuales: individual}
	cliente := clientes.Nuevo(productosURL, stockURL)
	productosOficiales := clientes.NuevoProductosOficial(productosURL)
	productos := service.ProductosConPrecio{Fichas: productosOficiales}
	var stock service.Stock = service.StockPorLoteProtegido{Verificador: datos, Proveedor: cliente}
	if individual {
		stock = service.CoordinadorStock{Diario: datos, Proveedor: movimientos}
	}
	return service.Servicio{Datos: datos, Productos: productos, Catalogo: productosOficiales, Stock: stock}, nil
}
