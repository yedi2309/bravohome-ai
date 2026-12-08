package usecases

import (
	"context"
	"strings"

	"github.com/yedi2309/bravohome-ai/backend/internal/application/ports/in"
)

// DemoEmail es la cuenta del modo demo.
const DemoEmail = "demo@example.com"

// demoInventoryCSV son los 6 artículos Z-Wave de ejemplo del modo demo.
const demoInventoryCSV = `BH.import_ref,BH.location,BH.tags,BH.name,BH.description,BH.quantity,BH.manufacturer,BH.model_number,BH.purchase_date,BH.purchase_from,BH.purchase_price,BH.warranty_expires,BH.field.Protocol
demo-zw-01,Living Room,IOT;Electronics,Z-Wave Smart Plug,Enchufe inteligente con medición de consumo,2,Aeotec,ZW175,2024-03-14,Amazon,34.99,2026-03-14,Z-Wave Plus
demo-zw-02,Garage,IOT;Important,Z-Wave Door Sensor,Sensor de apertura de la puerta del garaje,1,Aeotec,ZWA011,2024-04-02,Amazon,29.99,2026-04-02,Z-Wave Plus
demo-zw-03,Kitchen,IOT;Appliances,Z-Wave Water Leak Sensor,Detector de fugas bajo el fregadero,1,Fibaro,FGFS-101,2023-11-20,PcComponentes,44.90,2025-11-20,Z-Wave
demo-zw-04,Office,IOT;Servers,Z-Wave USB Controller,Controlador USB del servidor domótico,1,Zooz,ZST39,2024-01-08,Zooz Store,32.95,2026-01-08,Z-Wave 800
demo-zw-05,Bedroom,IOT,Z-Wave Motion Sensor,Sensor de movimiento y luminosidad,1,Aeotec,ZWA024,2024-05-21,Amazon,49.99,2026-05-21,Z-Wave Plus
demo-zw-06,Basement,IOT;Important,Z-Wave Siren,Sirena interior de alarma,1,Aeotec,ZW164,2023-09-30,Amazon,59.00,2025-09-30,Z-Wave Plus
`

// DemoSeedUseCase implementa in.DemoSeeder (seed_database al arrancar con
// BRAVOHOME_DEMO=true).
type DemoSeedUseCase struct {
	auth     *AuthUseCase
	transfer *TransferUseCase
	password string
}

var _ in.DemoSeeder = (*DemoSeedUseCase)(nil)

// NewDemoSeedUseCase crea el sembrador.
func NewDemoSeedUseCase(auth *AuthUseCase, transfer *TransferUseCase, password string) *DemoSeedUseCase {
	return &DemoSeedUseCase{auth: auth, transfer: transfer, password: password}
}

// SeedDemo crea la cuenta demo y, solo si es nueva, importa el inventario de
// ejemplo con el importador CSV (mismas validaciones que una importación real).
func (s *DemoSeedUseCase) SeedDemo(ctx context.Context) error {
	actor, created, err := s.auth.DemoAccount(ctx, DemoEmail, s.password)
	if err != nil || !created {
		return err
	}
	_, err = s.transfer.ImportCSV(ctx, actor, strings.NewReader(demoInventoryCSV))
	return err
}
