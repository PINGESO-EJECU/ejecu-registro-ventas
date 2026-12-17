package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

var (
	// ErrDesbordamiento se devuelve si cantidad * precio o la suma total supera int64.
	ErrDesbordamiento = errors.New("desbordamiento aritmetico al calcular montos de la venta")
	// ErrProductoDuplicado impide enviar el mismo producto dos veces en lineas distintas
	// para evitar descuentos ambiguos en Stock.
	ErrProductoDuplicado = errors.New("no se permiten productos duplicados en una misma venta")
	// ErrFirmaPagoInvalida indica posible spoofing o alteracion del webhook de pago.
	ErrFirmaPagoInvalida = errors.New("firma de confirmacion de pago invalida")
)

// LineaValidada representa un item cuya existencia y precio comercial fueron
// obtenidos desde la fuente oficial (nunca desde el cuerpo enviado por el cliente).
type LineaValidada struct {
	ProductoID     string
	Cantidad       int64
	PrecioUnitario int64
}

// CalcularTotalSeguro calcula el subtotal de cada linea y el total en pesos (int64)
// previniendo desbordamientos silenciosos y lineas con productos duplicados.
func CalcularTotalSeguro(lineas []LineaValidada) (int64, error) {
	vistos := make(map[string]struct{}, len(lineas))
	var total int64

	for _, l := range lineas {
		// Evita cantidades nulas o negativas y precios negativos.
		if l.Cantidad <= 0 || l.PrecioUnitario < 0 {
			return 0, errors.New("cantidad o precio unitario invalido")
		}
		// Evita que un cliente duplique un producto para burlar validaciones de saldo.
		if _, repetido := vistos[l.ProductoID]; repetido {
			return 0, fmt.Errorf("%w: %s", ErrProductoDuplicado, l.ProductoID)
		}
		vistos[l.ProductoID] = struct{}{}

		// Verificacion explicita contra overflow en multiplicacion.
		if l.PrecioUnitario > 0 && l.Cantidad > math.MaxInt64/l.PrecioUnitario {
			return 0, ErrDesbordamiento
		}
		subtotal := l.PrecioUnitario * l.Cantidad

		// Verificacion explicita contra overflow en suma acumulada.
		if subtotal > math.MaxInt64-total {
			return 0, ErrDesbordamiento
		}
		total += subtotal
	}

	return total, nil
}

// GenerarHuellaCanonica crea un SHA-256 determinista del pedido.
// Aunque el cliente envie los productos en distinto orden, la huella es la misma;
// pero si reutiliza la misma Idempotency-Key cambiando cantidades, productos,
// medio de pago o app origen, la huella cambia y el servicio rechaza con 409 Conflict.
func GenerarHuellaCanonica(appID string, vendedorID string, medioPago string, lineas []LineaValidada) string {
	// Ordenamos una copia para que el orden de las lineas no altere la huella.
	ordenadas := make([]string, 0, len(lineas))
	for _, l := range lineas {
		ordenadas = append(ordenadas, fmt.Sprintf("%s:%d", strings.ToLower(strings.TrimSpace(l.ProductoID)), l.Cantidad))
	}
	sort.Strings(ordenadas)

	canonico := fmt.Sprintf("app=%s|vendedor=%s|pago=%s|items=%s",
		strings.TrimSpace(appID),
		strings.TrimSpace(vendedorID),
		strings.ToLower(strings.TrimSpace(medioPago)),
		strings.Join(ordenadas, ","),
	)
	sum := sha256.Sum256([]byte(canonico))
	return hex.EncodeToString(sum[:])
}

// VerificarFirmaPagoHMAC valida en tiempo constante la firma HMAC-SHA256
// enviada por una pasarela o microservicio de pagos antes de confirmar la venta.
// Usar hmac.Equal evita ataques de temporizacion (timing attacks) y spoofing.
func VerificarFirmaPagoHMAC(cuerpo []byte, firmaHexRecibida string, secreto []byte) error {
	if len(secreto) == 0 || strings.TrimSpace(firmaHexRecibida) == "" {
		return ErrFirmaPagoInvalida
	}
	firmaRecibida, err := hex.DecodeString(strings.TrimSpace(firmaHexRecibida))
	if err != nil {
		return ErrFirmaPagoInvalida
	}
	mac := hmac.New(sha256.New, secreto)
	mac.Write(cuerpo)
	firmaEsperada := mac.Sum(nil)

	if !hmac.Equal(firmaRecibida, firmaEsperada) {
		return ErrFirmaPagoInvalida
	}
	return nil
}