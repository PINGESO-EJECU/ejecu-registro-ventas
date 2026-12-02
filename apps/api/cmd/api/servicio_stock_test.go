package main

import "testing"

func TestProtocoloStock(t *testing.T) {
	for _, c := range []struct {
		env, modo          string
		individual, valido bool
	}{
		{"dev", "", false, true}, {"test", "lote-simulado", false, true},
		{"dev", "individual", true, true}, {"prod", "individual", true, true},
		{"prod", "", false, false}, {"prod", "lote-simulado", false, false},
		{"dev", "desconocido", false, false},
	} {
		t.Run(c.env+"/"+c.modo, func(t *testing.T) {
			individual, err := protocoloStock(c.env, c.modo)
			if (err == nil) != c.valido || individual != c.individual {
				t.Fatalf("modo: %v, error: %v", individual, err)
			}
		})
	}
}
