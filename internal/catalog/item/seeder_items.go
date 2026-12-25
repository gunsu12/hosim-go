package item

import (
	"errors"
	"fmt"
	"log"
	"time"
	"uuid"

	"hosim-go/pkg/enums"

	"gorm.io/gorm"
)

const catalogSeederActor = "system-seeder"

func sterilizationPtr(m enums.SterilizationMethod) *enums.SterilizationMethod {
	return &m
}

// UnitSeedSpec mendefinisikan konfigurasi satuan (UOM) untuk data seeder item
type UnitSeedSpec struct {
	UnitName         string
	ConversionFactor float64
	IsBaseUnit       bool
	IsPurchaseUnit   bool
	IsDispenseUnit   bool
}

// MedicationItemSeedSpec mendefinisikan spesifikasi seeder untuk item obat (MEDICATION)
type MedicationItemSeedSpec struct {
	Code               string
	Name               string
	GenericName        *string
	CategoryCode       string
	ProductLineCode    string
	KFACode            *string
	BPOMNIE            *string
	DosageForm         *string
	StrengthAmount     *string
	StrengthUnit       *string
	DefaultRoute       *string
	MedicationType     enums.MedicationType
	IsHighAlert        bool
	IsLASA             bool
	IsFornas           bool
	IsAntibiotic       bool
	StorageTemperature *string
	Units              []UnitSeedSpec
}

// GeneralItemSeedSpec mendefinisikan spesifikasi seeder untuk item barang umum / BMHP (GENERAL)
type GeneralItemSeedSpec struct {
	Code                string
	Name                string
	GenericName         *string
	CategoryCode        string
	ProductLineCode     string
	GeneralType         enums.GeneralType
	IsSterile           bool
	IsDisposable        bool
	IsCSSDItem          bool
	SterilizationMethod *enums.SterilizationMethod
	Units               []UnitSeedSpec
}

// TariffItemSeedSpec mendefinisikan spesifikasi seeder untuk item tarif layanan (TARIFF)
type TariffItemSeedSpec struct {
	Code         string
	Name         string
	CategoryCode string
	BaseUnitName string
	NameAlias    *string
	ChargeType   enums.ChargeType
	Notes        *string
}

// DefaultMedicationItems memuat 25 data master obat standar rumah sakit (MED-001 s.d. MED-025)
var DefaultMedicationItems = []MedicationItemSeedSpec{
	// CAT-MED-GENERIK (9 items)
	{
		Code:               "MED-001",
		Name:               "Paracetamol 500 mg Tablet",
		GenericName:        strPtr("Acetaminophen"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000101"),
		BPOMNIE:            strPtr("GBL1200100110A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("500"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeBebas,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-002",
		Name:               "Amoxicillin 500 mg Kaplet",
		GenericName:        strPtr("Amoxicillin Trihydrate"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000102"),
		BPOMNIE:            strPtr("GKL1200200109A1"),
		DosageForm:         strPtr("Kaplet"),
		StrengthAmount:     strPtr("500"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsFornas:           true,
		IsAntibiotic:       true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Kaplet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-003",
		Name:               "Cefadroxil 500 mg Kapsul",
		GenericName:        strPtr("Cefadroxil Monohydrate"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000103"),
		BPOMNIE:            strPtr("GKL1200300101A1"),
		DosageForm:         strPtr("Kapsul"),
		StrengthAmount:     strPtr("500"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsLASA:             true,
		IsFornas:           true,
		IsAntibiotic:       true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Kapsul", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-004",
		Name:               "Ciprofloxacin 500 mg Tablet",
		GenericName:        strPtr("Ciprofloxacin HCl"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000104"),
		BPOMNIE:            strPtr("GKL1200400117A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("500"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsFornas:           true,
		IsAntibiotic:       true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-005",
		Name:               "Omeprazole 20 mg Kapsul",
		GenericName:        strPtr("Omeprazole"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000105"),
		BPOMNIE:            strPtr("GKL1200500101A1"),
		DosageForm:         strPtr("Kapsul"),
		StrengthAmount:     strPtr("20"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Kapsul", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 30, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-006",
		Name:               "Ondansetron 4 mg/2 mL Injeksi",
		GenericName:        strPtr("Ondansetron HCl"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000106"),
		BPOMNIE:            strPtr("GKL1200600143A1"),
		DosageForm:         strPtr("Injeksi"),
		StrengthAmount:     strPtr("4"),
		StrengthUnit:       strPtr("mg/2mL"),
		DefaultRoute:       strPtr("IV"),
		MedicationType:     enums.MedicationTypeKeras,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Ampul", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 5, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-007",
		Name:               "Ceftriaxone 1 g Serbuk Injeksi",
		GenericName:        strPtr("Ceftriaxone Sodium"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000107"),
		BPOMNIE:            strPtr("GKL1200700144A1"),
		DosageForm:         strPtr("Serbuk Injeksi"),
		StrengthAmount:     strPtr("1"),
		StrengthUnit:       strPtr("g"),
		DefaultRoute:       strPtr("IV"),
		MedicationType:     enums.MedicationTypeKeras,
		IsLASA:             true,
		IsFornas:           true,
		IsAntibiotic:       true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Vial", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 10, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-008",
		Name:               "Natrium Klorida (NaCl) 0.9% 500 mL Infus",
		GenericName:        strPtr("Sodium Chloride 0.9%"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000108"),
		BPOMNIE:            strPtr("GKL1200800149A1"),
		DosageForm:         strPtr("Infus"),
		StrengthAmount:     strPtr("0.9"),
		StrengthUnit:       strPtr("%"),
		DefaultRoute:       strPtr("IV"),
		MedicationType:     enums.MedicationTypeKeras,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Botol", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Karton", ConversionFactor: 20, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-009",
		Name:               "Ringer Laktat (RL) 500 mL Infus",
		GenericName:        strPtr("Ringer Lactate"),
		CategoryCode:       "CAT-MED-GENERIK",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000109"),
		BPOMNIE:            strPtr("GKL1200900149A1"),
		DosageForm:         strPtr("Infus"),
		StrengthAmount:     strPtr("500"),
		StrengthUnit:       strPtr("mL"),
		DefaultRoute:       strPtr("IV"),
		MedicationType:     enums.MedicationTypeKeras,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Botol", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Karton", ConversionFactor: 20, IsPurchaseUnit: true},
		},
	},

	// CAT-MED-PATEN (6 items)
	{
		Code:               "MED-010",
		Name:               "Sanmol 120 mg/5 mL Sirup 60 mL",
		GenericName:        strPtr("Paracetamol"),
		CategoryCode:       "CAT-MED-PATEN",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000110"),
		BPOMNIE:            strPtr("DBL1201000137A1"),
		DosageForm:         strPtr("Sirup"),
		StrengthAmount:     strPtr("120"),
		StrengthUnit:       strPtr("mg/5mL"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeBebas,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Botol", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Karton", ConversionFactor: 24, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-011",
		Name:               "Ketorolac Tromethamine 30 mg/mL Injeksi",
		GenericName:        strPtr("Ketorolac Tromethamine"),
		CategoryCode:       "CAT-MED-PATEN",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000111"),
		BPOMNIE:            strPtr("DKL1201100143A1"),
		DosageForm:         strPtr("Injeksi"),
		StrengthAmount:     strPtr("30"),
		StrengthUnit:       strPtr("mg/mL"),
		DefaultRoute:       strPtr("IV"),
		MedicationType:     enums.MedicationTypeKeras,
		IsLASA:             true,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Ampul", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 12, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-012",
		Name:               "Epinephrine 1 mg/mL Injeksi",
		GenericName:        strPtr("Epinephrine (Adrenaline)"),
		CategoryCode:       "CAT-MED-PATEN",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000112"),
		BPOMNIE:            strPtr("DKL1201200143A1"),
		DosageForm:         strPtr("Injeksi"),
		StrengthAmount:     strPtr("1"),
		StrengthUnit:       strPtr("mg/mL"),
		DefaultRoute:       strPtr("IV"),
		MedicationType:     enums.MedicationTypeKeras,
		IsHighAlert:        true,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Ampul", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 10, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-013",
		Name:               "Morfin HCl 10 mg/mL Injeksi",
		GenericName:        strPtr("Morphine Hydrochloride"),
		CategoryCode:       "CAT-MED-PATEN",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000113"),
		BPOMNIE:            strPtr("DKL1201300143A1"),
		DosageForm:         strPtr("Injeksi"),
		StrengthAmount:     strPtr("10"),
		StrengthUnit:       strPtr("mg/mL"),
		DefaultRoute:       strPtr("IV"),
		MedicationType:     enums.MedicationTypeNarkotika,
		IsHighAlert:        true,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Ampul", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 10, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-014",
		Name:               "Diazepam 5 mg Tablet",
		GenericName:        strPtr("Diazepam"),
		CategoryCode:       "CAT-MED-PATEN",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000114"),
		BPOMNIE:            strPtr("DKL1201400110A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("5"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypePsikotropika,
		IsLASA:             true,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-015",
		Name:               "Tremenza Tablet",
		GenericName:        strPtr("Pseudoephedrine HCl / Triprolidine HCl"),
		CategoryCode:       "CAT-MED-PATEN",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000115"),
		BPOMNIE:            strPtr("DTL1201500110A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("60/2.5"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypePrekursor,
		IsFornas:           false,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},

	// CAT-MED-OTC (4 items)
	{
		Code:               "MED-016",
		Name:               "Antasida DOEN Tablet Kunyah",
		GenericName:        strPtr("Aluminium Hydroxide / Magnesium Hydroxide"),
		CategoryCode:       "CAT-MED-OTC",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000116"),
		BPOMNIE:            strPtr("GBL1201600163A1"),
		DosageForm:         strPtr("Tablet Kunyah"),
		StrengthAmount:     strPtr("200/200"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeBebas,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-017",
		Name:               "Oralit 200 Serbuk Sachet",
		GenericName:        strPtr("Oral Rehydration Salts"),
		CategoryCode:       "CAT-MED-OTC",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000117"),
		BPOMNIE:            strPtr("GBL1201700123A1"),
		DosageForm:         strPtr("Serbuk Oral"),
		StrengthAmount:     strPtr("200"),
		StrengthUnit:       strPtr("mL"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeBebas,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Sachet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-018",
		Name:               "Cetirizine 10 mg Tablet",
		GenericName:        strPtr("Cetirizine Dihydrochloride"),
		CategoryCode:       "CAT-MED-OTC",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000118"),
		BPOMNIE:            strPtr("GTL1201800117A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("10"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeBebas,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-019",
		Name:               "Vitamin C (Asam Askorbat) 500 mg Tablet",
		GenericName:        strPtr("Ascorbic Acid"),
		CategoryCode:       "CAT-MED-OTC",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000119"),
		BPOMNIE:            strPtr("GBL1201900110A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("500"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeBebas,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},

	// CAT-MED-KRONIS (6 items)
	{
		Code:               "MED-020",
		Name:               "Amlodipine 5 mg Tablet",
		GenericName:        strPtr("Amlodipine Besylate"),
		CategoryCode:       "CAT-MED-KRONIS",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000120"),
		BPOMNIE:            strPtr("GKL1202000110A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("5"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsLASA:             true,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 30, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-021",
		Name:               "Amlodipine 10 mg Tablet",
		GenericName:        strPtr("Amlodipine Besylate"),
		CategoryCode:       "CAT-MED-KRONIS",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000121"),
		BPOMNIE:            strPtr("GKL1202100110A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("10"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsLASA:             true,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 30, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-022",
		Name:               "Metformin HCl 500 mg Tablet",
		GenericName:        strPtr("Metformin Hydrochloride"),
		CategoryCode:       "CAT-MED-KRONIS",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000122"),
		BPOMNIE:            strPtr("GKL1202200110A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("500"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-023",
		Name:               "Glimepiride 2 mg Tablet",
		GenericName:        strPtr("Glimepiride"),
		CategoryCode:       "CAT-MED-KRONIS",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000123"),
		BPOMNIE:            strPtr("GKL1202300110A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("2"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsHighAlert:        true,
		IsLASA:             true,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 30, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-024",
		Name:               "Simvastatin 20 mg Tablet",
		GenericName:        strPtr("Simvastatin"),
		CategoryCode:       "CAT-MED-KRONIS",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000124"),
		BPOMNIE:            strPtr("GKL1202400117A1"),
		DosageForm:         strPtr("Tablet"),
		StrengthAmount:     strPtr("20"),
		StrengthUnit:       strPtr("mg"),
		DefaultRoute:       strPtr("Oral"),
		MedicationType:     enums.MedicationTypeKeras,
		IsFornas:           true,
		StorageTemperature: strPtr("Suhu Ruang (15-25C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Tablet", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Strip", ConversionFactor: 10, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 30, IsPurchaseUnit: true},
		},
	},
	{
		Code:               "MED-025",
		Name:               "Insulin Glargine 100 IU/mL Pen Injeksi 3 mL",
		GenericName:        strPtr("Insulin Glargine"),
		CategoryCode:       "CAT-MED-KRONIS",
		ProductLineCode:    "PL-OBAT-FARMASI",
		KFACode:            strPtr("93000125"),
		BPOMNIE:            strPtr("DKI1202500143A1"),
		DosageForm:         strPtr("Pen Injeksi"),
		StrengthAmount:     strPtr("100"),
		StrengthUnit:       strPtr("IU/mL"),
		DefaultRoute:       strPtr("SC"),
		MedicationType:     enums.MedicationTypeKeras,
		IsHighAlert:        true,
		IsLASA:             true,
		IsFornas:           true,
		StorageTemperature: strPtr("Kulkas (2-8C)"),
		Units: []UnitSeedSpec{
			{UnitName: "Pen", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 5, IsPurchaseUnit: true},
		},
	},
}

// DefaultGeneralItems memuat 25 data master barang umum, BMHP, CSSD & logistik (GEN-001 s.d. GEN-025)
var DefaultGeneralItems = []GeneralItemSeedSpec{
	// CAT-GEN-BMHP-MEDIS / PL-BMHP-MEDIS (12 items)
	{
		Code:            "GEN-001",
		Name:            "Spuit Disposable 3 mL",
		GenericName:     strPtr("Disposable Syringe 3 mL with Needle"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       true,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-002",
		Name:            "Spuit Disposable 5 mL",
		GenericName:     strPtr("Disposable Syringe 5 mL with Needle"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       true,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-003",
		Name:            "Spuit Disposable 10 mL",
		GenericName:     strPtr("Disposable Syringe 10 mL with Needle"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       true,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-004",
		Name:            "Infus Set Makro Dewasa",
		GenericName:     strPtr("Adult Macro Infusion Set"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       true,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Set", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-005",
		Name:            "IV Catheter (Abocath) 20G",
		GenericName:     strPtr("Peripheral IV Cannula 20G"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       true,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-006",
		Name:            "IV Catheter (Abocath) 22G",
		GenericName:     strPtr("Peripheral IV Cannula 22G"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       true,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-007",
		Name:            "Kasa Steril 16x16 cm",
		GenericName:     strPtr("Sterile Gauze Pad 16x16 cm"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       true,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Lembar", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 16, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-008",
		Name:            "Sarung Tangan Bedah Steril No. 7.5",
		GenericName:     strPtr("Sterile Surgical Gloves Size 7.5"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       true,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pasang", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-009",
		Name:            "Sarung Tangan Pemeriksaan Nitril Size M",
		GenericName:     strPtr("Nitrile Examination Gloves Size M"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pasang", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-010",
		Name:            "Masker Bedah 3-Ply Earloop",
		GenericName:     strPtr("3-Ply Surgical Face Mask Earloop"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-011",
		Name:            "Alcohol Swab 70%",
		GenericName:     strPtr("Isopropyl Alcohol Swab Pad 70%"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-012",
		Name:            "Plester Medis Hipoalergenik 2.5 cm x 5 m",
		GenericName:     strPtr("Hypoallergenic Surgical Tape"),
		CategoryCode:    "CAT-GEN-BMHP-MEDIS",
		ProductLineCode: "PL-BMHP-MEDIS",
		GeneralType:     enums.GeneralTypeBMHPMedis,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Roll", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 12, IsPurchaseUnit: true},
		},
	},

	// CAT-GEN-LINEN-CSSD / PL-BMHP-MEDIS (5 items, all CSSD STEAM_AUTOCLAVE)
	{
		Code:                "GEN-013",
		Name:                "Set Instrumen Bedah Minor CSSD",
		GenericName:         strPtr("Minor Surgery Instrument Set"),
		CategoryCode:        "CAT-GEN-LINEN-CSSD",
		ProductLineCode:     "PL-BMHP-MEDIS",
		GeneralType:         enums.GeneralTypeInstrumenMedis,
		IsSterile:           true,
		IsDisposable:        false,
		IsCSSDItem:          true,
		SterilizationMethod: sterilizationPtr(enums.SterilizationMethodSteamAutoclave),
		Units: []UnitSeedSpec{
			{UnitName: "Set", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
		},
	},
	{
		Code:                "GEN-014",
		Name:                "Gunting Jaringan Metzenbaum 18 cm",
		GenericName:         strPtr("Metzenbaum Tissue Scissors 18 cm"),
		CategoryCode:        "CAT-GEN-LINEN-CSSD",
		ProductLineCode:     "PL-BMHP-MEDIS",
		GeneralType:         enums.GeneralTypeInstrumenMedis,
		IsSterile:           true,
		IsDisposable:        false,
		IsCSSDItem:          true,
		SterilizationMethod: sterilizationPtr(enums.SterilizationMethodSteamAutoclave),
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
		},
	},
	{
		Code:                "GEN-015",
		Name:                "Pinset Anatomis Stainless 14 cm",
		GenericName:         strPtr("Anatomic Dressing Forceps 14 cm"),
		CategoryCode:        "CAT-GEN-LINEN-CSSD",
		ProductLineCode:     "PL-BMHP-MEDIS",
		GeneralType:         enums.GeneralTypeInstrumenMedis,
		IsSterile:           true,
		IsDisposable:        false,
		IsCSSDItem:          true,
		SterilizationMethod: sterilizationPtr(enums.SterilizationMethodSteamAutoclave),
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
		},
	},
	{
		Code:                "GEN-016",
		Name:                "Duk Lubang Operasi Steril",
		GenericName:         strPtr("Sterile Fenestrated Surgical Drape"),
		CategoryCode:        "CAT-GEN-LINEN-CSSD",
		ProductLineCode:     "PL-BMHP-MEDIS",
		GeneralType:         enums.GeneralTypeLinen,
		IsSterile:           true,
		IsDisposable:        false,
		IsCSSDItem:          true,
		SterilizationMethod: sterilizationPtr(enums.SterilizationMethodSteamAutoclave),
		Units: []UnitSeedSpec{
			{UnitName: "Lembar", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
		},
	},
	{
		Code:                "GEN-017",
		Name:                "Jas Operasi Kain Steril",
		GenericName:         strPtr("Reusable Sterile Surgical Gown"),
		CategoryCode:        "CAT-GEN-LINEN-CSSD",
		ProductLineCode:     "PL-BMHP-MEDIS",
		GeneralType:         enums.GeneralTypeLinen,
		IsSterile:           true,
		IsDisposable:        false,
		IsCSSDItem:          true,
		SterilizationMethod: sterilizationPtr(enums.SterilizationMethodSteamAutoclave),
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
		},
	},

	// CAT-GEN-LOGISTIK (8 items)
	{
		Code:            "GEN-018",
		Name:            "Sprei Tempat Tidur Pasien Rawat Inap",
		GenericName:     strPtr("Hospital Patient Bed Sheet"),
		CategoryCode:    "CAT-GEN-LOGISTIK",
		ProductLineCode: "PL-LOGISTIK-UMUM",
		GeneralType:     enums.GeneralTypeLinen,
		IsSterile:       false,
		IsDisposable:    false,
		Units: []UnitSeedSpec{
			{UnitName: "Lembar", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Pak", ConversionFactor: 10, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-019",
		Name:            "Kertas HVS A4 80 gsm",
		GenericName:     strPtr("A4 Copy Paper 80 gsm"),
		CategoryCode:    "CAT-GEN-LOGISTIK",
		ProductLineCode: "PL-LOGISTIK-UMUM",
		GeneralType:     enums.GeneralTypeATK,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Rim", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Karton", ConversionFactor: 5, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-020",
		Name:            "Kertas Thermal Antrean & Struk 80x80 mm",
		GenericName:     strPtr("Thermal Receipt Paper Roll 80x80 mm"),
		CategoryCode:    "CAT-GEN-LOGISTIK",
		ProductLineCode: "PL-LOGISTIK-UMUM",
		GeneralType:     enums.GeneralTypeATK,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Roll", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Karton", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-021",
		Name:            "Map Berkas Rekam Medis Pasien",
		GenericName:     strPtr("Medical Record Folder"),
		CategoryCode:    "CAT-GEN-LOGISTIK",
		ProductLineCode: "PL-LOGISTIK-UMUM",
		GeneralType:     enums.GeneralTypeATK,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Pak", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-022",
		Name:            "Handrub Antiseptik Alkohol 70% 500 mL",
		GenericName:     strPtr("Antiseptic Hand Rub Solution 500 mL"),
		CategoryCode:    "CAT-GEN-LOGISTIK",
		ProductLineCode: "PL-LOGISTIK-UMUM",
		GeneralType:     enums.GeneralTypeKebersihan,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Botol", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Karton", ConversionFactor: 20, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-023",
		Name:            "Kantong Plastik Limbah Medis Infeksius Kuning",
		GenericName:     strPtr("Yellow Biohazard Waste Bag"),
		CategoryCode:    "CAT-GEN-LOGISTIK",
		ProductLineCode: "PL-LOGISTIK-UMUM",
		GeneralType:     enums.GeneralTypeKebersihan,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Roll", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Karton", ConversionFactor: 20, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-024",
		Name:            "Wadah Kemasan Makan Pasien Food-Grade",
		GenericName:     strPtr("Food-Grade Patient Meal Container"),
		CategoryCode:    "CAT-GEN-LOGISTIK",
		ProductLineCode: "PL-GIZI-DAPUR",
		GeneralType:     enums.GeneralTypeDapur,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Pak", ConversionFactor: 50, IsPurchaseUnit: true},
		},
	},
	{
		Code:            "GEN-025",
		Name:            "Gelang Identitas Pasien Thermal Dewasa",
		GenericName:     strPtr("Adult Thermal Patient ID Wristband"),
		CategoryCode:    "CAT-GEN-LOGISTIK",
		ProductLineCode: "PL-LOGISTIK-UMUM",
		GeneralType:     enums.GeneralTypeLainnya,
		IsSterile:       false,
		IsDisposable:    true,
		Units: []UnitSeedSpec{
			{UnitName: "Pcs", ConversionFactor: 1, IsBaseUnit: true, IsDispenseUnit: true},
			{UnitName: "Box", ConversionFactor: 100, IsPurchaseUnit: true},
		},
	},
}

// DefaultTariffItems memuat 25 data master tarif layanan rumah sakit (TAR-001 s.d. TAR-025)
var DefaultTariffItems = []TariffItemSeedSpec{
	// CAT-TAR-ADM (4 items)
	{
		Code:         "TAR-001",
		Name:         "Administrasi Pendaftaran Pasien Baru",
		CategoryCode: "CAT-TAR-ADM",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("New Patient Registration Fee"),
		ChargeType:   enums.ChargeTypeAdministrasi,
		Notes:        strPtr("Biaya administrasi registrasi awal, kartu pasien, dan pembuatan berkas rekam medis baru."),
	},
	{
		Code:         "TAR-002",
		Name:         "Administrasi Pendaftaran Pasien Lama Rawat Jalan",
		CategoryCode: "CAT-TAR-ADM",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("Existing Outpatient Registration Fee"),
		ChargeType:   enums.ChargeTypeAdministrasi,
		Notes:        strPtr("Biaya administrasi pendaftaran kunjungan ulang pasien poliklinik rawat jalan."),
	},
	{
		Code:         "TAR-003",
		Name:         "Administrasi Pendaftaran IGD",
		CategoryCode: "CAT-TAR-ADM",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("Emergency Department Registration Fee"),
		ChargeType:   enums.ChargeTypeAdministrasi,
		Notes:        strPtr("Biaya administrasi penerimaan pasien gawat darurat."),
	},
	{
		Code:         "TAR-004",
		Name:         "Administrasi Penerimaan & Pemulangan Rawat Inap",
		CategoryCode: "CAT-TAR-ADM",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("Inpatient Admission & Discharge Administration"),
		ChargeType:   enums.ChargeTypeAdministrasi,
		Notes:        strPtr("Biaya administrasi pengelolaan berkas masuk hingga pemulangan pasien rawat inap."),
	},

	// CAT-TAR-POLI (5 items)
	{
		Code:         "TAR-005",
		Name:         "Konsultasi & Pemeriksaan Dokter Umum",
		CategoryCode: "CAT-TAR-POLI",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("General Practitioner Consultation"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Pemeriksaan dan konsultasi medis oleh dokter umum di poliklinik rawat jalan."),
	},
	{
		Code:         "TAR-006",
		Name:         "Konsultasi & Pemeriksaan Dokter Spesialis",
		CategoryCode: "CAT-TAR-POLI",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("Specialist Doctor Consultation"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Pemeriksaan dan konsultasi medis oleh dokter spesialis di poliklinik rawat jalan."),
	},
	{
		Code:         "TAR-007",
		Name:         "Konsultasi & Pemeriksaan Dokter Gigi",
		CategoryCode: "CAT-TAR-POLI",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("Dentist Consultation"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Pemeriksaan dan konsultasi kesehatan gigi dan mulut di poliklinik gigi."),
	},
	{
		Code:         "TAR-008",
		Name:         "Konsultasi Gizi Klinik",
		CategoryCode: "CAT-TAR-POLI",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("Clinical Nutrition Consultation"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Konseling dan asesmen diet oleh ahli gizi klinik."),
	},
	{
		Code:         "TAR-009",
		Name:         "Pemeriksaan Dokter Jaga IGD",
		CategoryCode: "CAT-TAR-POLI",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("ER Duty Physician Examination"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Pemeriksaan awal dan stabilisasi oleh dokter jaga instalasi gawat darurat."),
	},

	// CAT-TAR-RANAP (5 items)
	{
		Code:         "TAR-010",
		Name:         "Sewa Kamar Rawat Inap Kelas 3",
		CategoryCode: "CAT-TAR-RANAP",
		BaseUnitName: "Hari",
		NameAlias:    strPtr("Inpatient Room Charge Class 3"),
		ChargeType:   enums.ChargeTypeAkomodasi,
		Notes:        strPtr("Tarif akomodasi kamar rawat inap kelas 3 per hari perawatan."),
	},
	{
		Code:         "TAR-011",
		Name:         "Sewa Kamar Rawat Inap Kelas 2",
		CategoryCode: "CAT-TAR-RANAP",
		BaseUnitName: "Hari",
		NameAlias:    strPtr("Inpatient Room Charge Class 2"),
		ChargeType:   enums.ChargeTypeAkomodasi,
		Notes:        strPtr("Tarif akomodasi kamar rawat inap kelas 2 per hari perawatan."),
	},
	{
		Code:         "TAR-012",
		Name:         "Sewa Kamar Rawat Inap Kelas 1",
		CategoryCode: "CAT-TAR-RANAP",
		BaseUnitName: "Hari",
		NameAlias:    strPtr("Inpatient Room Charge Class 1"),
		ChargeType:   enums.ChargeTypeAkomodasi,
		Notes:        strPtr("Tarif akomodasi kamar rawat inap kelas 1 per hari perawatan."),
	},
	{
		Code:         "TAR-013",
		Name:         "Sewa Kamar Rawat Inap VIP",
		CategoryCode: "CAT-TAR-RANAP",
		BaseUnitName: "Hari",
		NameAlias:    strPtr("Inpatient Room Charge VIP"),
		ChargeType:   enums.ChargeTypeAkomodasi,
		Notes:        strPtr("Tarif akomodasi kamar rawat inap VIP per hari perawatan."),
	},
	{
		Code:         "TAR-014",
		Name:         "Sewa Ruang Perawatan Intensif (ICU)",
		CategoryCode: "CAT-TAR-RANAP",
		BaseUnitName: "Hari",
		NameAlias:    strPtr("Intensive Care Unit (ICU) Room Charge"),
		ChargeType:   enums.ChargeTypeAkomodasi,
		Notes:        strPtr("Tarif akomodasi ruang perawatan intensif dengan monitoring penuh per hari."),
	},

	// CAT-TAR-TINDAKAN (6 items)
	{
		Code:         "TAR-015",
		Name:         "Pemasangan Infus (IV Line Insertion)",
		CategoryCode: "CAT-TAR-TINDAKAN",
		BaseUnitName: "Tindakan",
		NameAlias:    strPtr("IV Line Insertion"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Tindakan pemasangan akses vena perifer (tidak termasuk BMHP dan cairan infus)."),
	},
	{
		Code:         "TAR-016",
		Name:         "Perawatan Luka Sedang / Ganti Verban",
		CategoryCode: "CAT-TAR-TINDAKAN",
		BaseUnitName: "Tindakan",
		NameAlias:    strPtr("Moderate Wound Care / Dressing Change"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Tindakan pembersihan luka dan penggantian balutan steril."),
	},
	{
		Code:         "TAR-017",
		Name:         "Jahit Luka Sederhana (1-5 Jahitan)",
		CategoryCode: "CAT-TAR-TINDAKAN",
		BaseUnitName: "Tindakan",
		NameAlias:    strPtr("Simple Wound Suturing (1-5 Stitches)"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Tindakan penjahitan luka luar ringan dengan jumlah 1 sampai 5 jahitan."),
	},
	{
		Code:         "TAR-018",
		Name:         "Terapi Nebulisasi Pernapasan",
		CategoryCode: "CAT-TAR-TINDAKAN",
		BaseUnitName: "Sesi",
		NameAlias:    strPtr("Nebulizer Inhalation Therapy"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Tindakan pemberian obat inhalasi menggunakan alat nebulizer per sesi."),
	},
	{
		Code:         "TAR-019",
		Name:         "Pemasangan Kateter Urin (Foley Catheter)",
		CategoryCode: "CAT-TAR-TINDAKAN",
		BaseUnitName: "Tindakan",
		NameAlias:    strPtr("Foley Catheter Insertion"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Tindakan pemasangan kateter urin menetap steril."),
	},
	{
		Code:         "TAR-020",
		Name:         "Visite Dokter Spesialis Rawat Inap",
		CategoryCode: "CAT-TAR-TINDAKAN",
		BaseUnitName: "Hari",
		NameAlias:    strPtr("Inpatient Specialist Ward Visit"),
		ChargeType:   enums.ChargeTypeTindakan,
		Notes:        strPtr("Jasa visite harian dan evaluasi klinis dokter penanggung jawab pelayanan (DPJP)."),
	},

	// CAT-TAR-PENUNJANG (5 items)
	{
		Code:         "TAR-021",
		Name:         "Pemeriksaan Hematologi Darah Lengkap (CBC)",
		CategoryCode: "CAT-TAR-PENUNJANG",
		BaseUnitName: "Pemeriksaan",
		NameAlias:    strPtr("Complete Blood Count (CBC)"),
		ChargeType:   enums.ChargeTypePenunjang,
		Notes:        strPtr("Pemeriksaan laboratorium hematologi rutin (Hb, Leukosit, Trombosit, Hematokrit, Eritrosit)."),
	},
	{
		Code:         "TAR-022",
		Name:         "Pemeriksaan Gula Darah Sewaktu (GDS)",
		CategoryCode: "CAT-TAR-PENUNJANG",
		BaseUnitName: "Pemeriksaan",
		NameAlias:    strPtr("Random Blood Glucose Test"),
		ChargeType:   enums.ChargeTypePenunjang,
		Notes:        strPtr("Pemeriksaan kadar glukosa darah sewaktu di laboratorium."),
	},
	{
		Code:         "TAR-023",
		Name:         "Pemeriksaan Urinalisis Lengkap",
		CategoryCode: "CAT-TAR-PENUNJANG",
		BaseUnitName: "Pemeriksaan",
		NameAlias:    strPtr("Complete Urinalysis"),
		ChargeType:   enums.ChargeTypePenunjang,
		Notes:        strPtr("Pemeriksaan makroskopis, kimia, dan sedimen urin di laboratorium."),
	},
	{
		Code:         "TAR-024",
		Name:         "Foto Rontgen Thorax PA",
		CategoryCode: "CAT-TAR-PENUNJANG",
		BaseUnitName: "Pemeriksaan",
		NameAlias:    strPtr("Chest X-Ray PA"),
		ChargeType:   enums.ChargeTypePenunjang,
		Notes:        strPtr("Pemeriksaan radiologi foto polos dada posisi posteroanterior beserta ekspertise."),
	},
	{
		Code:         "TAR-025",
		Name:         "Layanan Ambulans Transportasi Pasien Dalam Kota",
		CategoryCode: "CAT-TAR-PENUNJANG",
		BaseUnitName: "Kali",
		NameAlias:    strPtr("In-City Patient Ambulance Transport"),
		ChargeType:   enums.ChargeTypeLainnya,
		Notes:        strPtr("Layanan transportasi ambulans non-rujukan luar kota beserta fasilitas standar."),
	},
}

// SeedCatalogItems memastikan master kategori & lini produk tersedia, lalu mengisi seluruh item obat, barang umum, dan tarif pada site default
func SeedCatalogItems(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedCatalogItemsForSite(db, siteID)
}

// SeedCatalogItemsForSite memastikan master kategori & lini produk tersedia, lalu mengisi seluruh item obat, barang umum, dan tarif untuk satu site
func SeedCatalogItemsForSite(db *gorm.DB, siteID string) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}
	if err := SeedItemCategoriesForSite(db, siteID); err != nil {
		return err
	}
	if err := SeedItemProductLinesForSite(db, siteID); err != nil {
		return err
	}
	return seedAllItemsForSite(db, siteID)
}

// SeedMedicationItems memastikan master kategori & lini produk tersedia, lalu mengisi data master obat pada site default secara idempoten
func SeedMedicationItems(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedMedicationItemsForSite(db, siteID)
}

// SeedMedicationItemsForSite memastikan master kategori & lini produk tersedia, lalu mengisi data master obat untuk satu site secara idempoten
func SeedMedicationItemsForSite(db *gorm.DB, siteID string) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}
	if err := SeedItemCategoriesForSite(db, siteID); err != nil {
		return err
	}
	if err := SeedItemProductLinesForSite(db, siteID); err != nil {
		return err
	}
	return runCatalogItemTx(db, siteID, func(tx *gorm.DB, cats map[string]ItemCategory, pls map[string]string) error {
		return seedMedicationItemsTx(tx, siteID, cats, pls)
	})
}

// SeedGeneralItems memastikan master kategori & lini produk tersedia, lalu mengisi data master barang umum pada site default secara idempoten
func SeedGeneralItems(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedGeneralItemsForSite(db, siteID)
}

// SeedGeneralItemsForSite memastikan master kategori & lini produk tersedia, lalu mengisi data master barang umum untuk satu site secara idempoten
func SeedGeneralItemsForSite(db *gorm.DB, siteID string) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}
	if err := SeedItemCategoriesForSite(db, siteID); err != nil {
		return err
	}
	if err := SeedItemProductLinesForSite(db, siteID); err != nil {
		return err
	}
	return runCatalogItemTx(db, siteID, func(tx *gorm.DB, cats map[string]ItemCategory, pls map[string]string) error {
		return seedGeneralItemsTx(tx, siteID, cats, pls)
	})
}

// SeedTariffItems memastikan master kategori tersedia, lalu mengisi data master tarif layanan pada site default secara idempoten
func SeedTariffItems(db *gorm.DB) error {
	siteID, err := resolveDefaultSiteID(db)
	if err != nil {
		return err
	}
	return SeedTariffItemsForSite(db, siteID)
}

// SeedTariffItemsForSite memastikan master kategori tersedia, lalu mengisi data master tarif layanan untuk satu site secara idempoten
func SeedTariffItemsForSite(db *gorm.DB, siteID string) error {
	if db == nil {
		return errors.New("koneksi database tidak boleh nil")
	}
	if err := SeedItemCategoriesForSite(db, siteID); err != nil {
		return err
	}
	return runCatalogItemTx(db, siteID, func(tx *gorm.DB, cats map[string]ItemCategory, _ map[string]string) error {
		return seedTariffItemsTx(tx, siteID, cats)
	})
}

func seedAllItemsForSite(db *gorm.DB, siteID string) error {
	return runCatalogItemTx(db, siteID, func(tx *gorm.DB, cats map[string]ItemCategory, pls map[string]string) error {
		if err := seedMedicationItemsTx(tx, siteID, cats, pls); err != nil {
			return err
		}
		if err := seedGeneralItemsTx(tx, siteID, cats, pls); err != nil {
			return err
		}
		if err := seedTariffItemsTx(tx, siteID, cats); err != nil {
			return err
		}
		return nil
	})
}

func runCatalogItemTx(db *gorm.DB, siteID string, fn func(tx *gorm.DB, cats map[string]ItemCategory, pls map[string]string) error) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if tx.Dialector != nil && tx.Dialector.Name() == "postgres" {
			if err := tx.Exec("SELECT pg_advisory_xact_lock(hashtext('catalog_item_seeder:' || ?))", siteID).Error; err != nil {
				return fmt.Errorf("gagal memperoleh advisory lock catalog item seeder: %w", err)
			}
		}

		cats, err := loadActiveCategoriesByCode(tx, siteID)
		if err != nil {
			return err
		}

		pls, err := loadActiveProductLineIDsByCode(tx, siteID)
		if err != nil {
			return err
		}

		return fn(tx, cats, pls)
	})
}

func loadActiveCategoriesByCode(tx *gorm.DB, siteID string) (map[string]ItemCategory, error) {
	var list []ItemCategory
	if err := tx.Where("site_id = ?", siteID).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("gagal membaca daftar kategori item: %w", err)
	}
	result := make(map[string]ItemCategory, len(list))
	for _, cat := range list {
		result[cat.Code] = cat
	}
	return result, nil
}

func loadActiveProductLineIDsByCode(tx *gorm.DB, siteID string) (map[string]string, error) {
	var list []ItemProductLine
	if err := tx.Where("site_id = ?", siteID).Find(&list).Error; err != nil {
		return nil, fmt.Errorf("gagal membaca daftar lini produk item: %w", err)
	}
	result := make(map[string]string, len(list))
	for _, pl := range list {
		result[pl.Code] = pl.ID
	}
	return result, nil
}

func seedMedicationItemsTx(tx *gorm.DB, siteID string, cats map[string]ItemCategory, pls map[string]string) error {
	now := time.Now().UTC()
	created := 0
	existing := 0

	for _, spec := range DefaultMedicationItems {
		var count int64
		if err := tx.Model(&Item{}).Where("site_id = ? AND code = ?", siteID, spec.Code).Count(&count).Error; err != nil {
			return fmt.Errorf("gagal memeriksa item obat %s: %w", spec.Code, err)
		}
		if count > 0 {
			existing++
			continue
		}

		cat, ok := cats[spec.CategoryCode]
		if !ok {
			return fmt.Errorf("kategori %s untuk item obat %s tidak ditemukan", spec.CategoryCode, spec.Code)
		}
		if cat.ItemType != enums.ItemTypeMedication {
			return fmt.Errorf("kategori %s memiliki tipe %s, bukan MEDICATION (item %s)", spec.CategoryCode, cat.ItemType, spec.Code)
		}

		plID, ok := pls[spec.ProductLineCode]
		if !ok {
			return fmt.Errorf("lini produk %s untuk item obat %s tidak ditemukan", spec.ProductLineCode, spec.Code)
		}
		plIDCopy := plID

		itemID := uuid.NewV7().String()
		baseItem := Item{
			ID:            itemID,
			SiteID:        siteID,
			Code:          spec.Code,
			Name:          spec.Name,
			GenericName:   spec.GenericName,
			ItemType:      enums.ItemTypeMedication,
			CategoryID:    cat.ID,
			ProductLineID: &plIDCopy,
			IsActive:      true,
			CreatedAt:     now,
			CreatedBy:     catalogSeederActor,
			UpdatedAt:     now,
			UpdatedBy:     catalogSeederActor,
		}
		med := ItemMedication{
			ItemID:             itemID,
			KFACode:            spec.KFACode,
			BPOMNIE:            spec.BPOMNIE,
			DosageForm:         spec.DosageForm,
			StrengthAmount:     spec.StrengthAmount,
			StrengthUnit:       spec.StrengthUnit,
			DefaultRoute:       spec.DefaultRoute,
			MedicationType:     spec.MedicationType,
			IsHighAlert:        spec.IsHighAlert,
			IsLASA:             spec.IsLASA,
			IsFornas:           spec.IsFornas,
			IsAntibiotic:       spec.IsAntibiotic,
			StorageTemperature: spec.StorageTemperature,
			CreatedAt:          now,
			CreatedBy:          catalogSeederActor,
			UpdatedAt:          now,
			UpdatedBy:          catalogSeederActor,
		}

		if err := tx.Create(&baseItem).Error; err != nil {
			return fmt.Errorf("gagal membuat item obat %s: %w", spec.Code, err)
		}
		if err := tx.Create(&med).Error; err != nil {
			return fmt.Errorf("gagal membuat detail obat %s: %w", spec.Code, err)
		}
		for _, u := range spec.Units {
			unit := ItemUnit{
				ID:               uuid.NewV7().String(),
				ItemID:           itemID,
				UnitName:         u.UnitName,
				ConversionFactor: u.ConversionFactor,
				IsBaseUnit:       u.IsBaseUnit,
				IsPurchaseUnit:   u.IsPurchaseUnit,
				IsDispenseUnit:   u.IsDispenseUnit,
				CreatedAt:        now,
				CreatedBy:        catalogSeederActor,
				UpdatedAt:        now,
				UpdatedBy:        catalogSeederActor,
			}
			if err := tx.Create(&unit).Error; err != nil {
				return fmt.Errorf("gagal membuat satuan %s untuk item obat %s: %w", u.UnitName, spec.Code, err)
			}
		}
		created++
	}

	log.Printf("[SEEDER] Item Obat (MEDICATION): %d dibuat, %d sudah ada (total %d).\n", created, existing, len(DefaultMedicationItems))
	return nil
}

func seedGeneralItemsTx(tx *gorm.DB, siteID string, cats map[string]ItemCategory, pls map[string]string) error {
	now := time.Now().UTC()
	created := 0
	existing := 0

	for _, spec := range DefaultGeneralItems {
		var count int64
		if err := tx.Model(&Item{}).Where("site_id = ? AND code = ?", siteID, spec.Code).Count(&count).Error; err != nil {
			return fmt.Errorf("gagal memeriksa item barang umum %s: %w", spec.Code, err)
		}
		if count > 0 {
			existing++
			continue
		}

		cat, ok := cats[spec.CategoryCode]
		if !ok {
			return fmt.Errorf("kategori %s untuk item barang umum %s tidak ditemukan", spec.CategoryCode, spec.Code)
		}
		if cat.ItemType != enums.ItemTypeGeneral {
			return fmt.Errorf("kategori %s memiliki tipe %s, bukan GENERAL (item %s)", spec.CategoryCode, cat.ItemType, spec.Code)
		}

		plID, ok := pls[spec.ProductLineCode]
		if !ok {
			return fmt.Errorf("lini produk %s untuk item barang umum %s tidak ditemukan", spec.ProductLineCode, spec.Code)
		}
		plIDCopy := plID

		if spec.IsCSSDItem && (spec.SterilizationMethod == nil || !spec.SterilizationMethod.IsValid()) {
			return fmt.Errorf("item CSSD %s wajib memiliki metode sterilisasi valid", spec.Code)
		}

		itemID := uuid.NewV7().String()
		baseItem := Item{
			ID:            itemID,
			SiteID:        siteID,
			Code:          spec.Code,
			Name:          spec.Name,
			GenericName:   spec.GenericName,
			ItemType:      enums.ItemTypeGeneral,
			CategoryID:    cat.ID,
			ProductLineID: &plIDCopy,
			IsActive:      true,
			CreatedAt:     now,
			CreatedBy:     catalogSeederActor,
			UpdatedAt:     now,
			UpdatedBy:     catalogSeederActor,
		}
		gen := ItemGeneral{
			ItemID:              itemID,
			GeneralType:         spec.GeneralType,
			IsSterile:           spec.IsSterile,
			IsDisposable:        spec.IsDisposable,
			IsCSSDItem:          spec.IsCSSDItem,
			SterilizationMethod: spec.SterilizationMethod,
			CreatedAt:           now,
			CreatedBy:           catalogSeederActor,
			UpdatedAt:           now,
			UpdatedBy:           catalogSeederActor,
		}

		if err := tx.Create(&baseItem).Error; err != nil {
			return fmt.Errorf("gagal membuat item barang umum %s: %w", spec.Code, err)
		}
		if err := tx.Create(&gen).Error; err != nil {
			return fmt.Errorf("gagal membuat detail barang umum %s: %w", spec.Code, err)
		}
		for _, u := range spec.Units {
			unit := ItemUnit{
				ID:               uuid.NewV7().String(),
				ItemID:           itemID,
				UnitName:         u.UnitName,
				ConversionFactor: u.ConversionFactor,
				IsBaseUnit:       u.IsBaseUnit,
				IsPurchaseUnit:   u.IsPurchaseUnit,
				IsDispenseUnit:   u.IsDispenseUnit,
				CreatedAt:        now,
				CreatedBy:        catalogSeederActor,
				UpdatedAt:        now,
				UpdatedBy:        catalogSeederActor,
			}
			if err := tx.Create(&unit).Error; err != nil {
				return fmt.Errorf("gagal membuat satuan %s untuk item barang umum %s: %w", u.UnitName, spec.Code, err)
			}
		}
		created++
	}

	log.Printf("[SEEDER] Item Barang Umum (GENERAL): %d dibuat, %d sudah ada (total %d).\n", created, existing, len(DefaultGeneralItems))
	return nil
}

func seedTariffItemsTx(tx *gorm.DB, siteID string, cats map[string]ItemCategory) error {
	now := time.Now().UTC()
	created := 0
	existing := 0

	for _, spec := range DefaultTariffItems {
		var count int64
		if err := tx.Model(&Item{}).Where("site_id = ? AND code = ?", siteID, spec.Code).Count(&count).Error; err != nil {
			return fmt.Errorf("gagal memeriksa item tarif %s: %w", spec.Code, err)
		}
		if count > 0 {
			existing++
			continue
		}

		cat, ok := cats[spec.CategoryCode]
		if !ok {
			return fmt.Errorf("kategori %s untuk item tarif %s tidak ditemukan", spec.CategoryCode, spec.Code)
		}
		if cat.ItemType != enums.ItemTypeTariff {
			return fmt.Errorf("kategori %s memiliki tipe %s, bukan TARIFF (item %s)", spec.CategoryCode, cat.ItemType, spec.Code)
		}

		baseUnitName := spec.BaseUnitName
		if baseUnitName == "" {
			baseUnitName = "Kali"
		}

		itemID := uuid.NewV7().String()
		baseItem := Item{
			ID:            itemID,
			SiteID:        siteID,
			Code:          spec.Code,
			Name:          spec.Name,
			ItemType:      enums.ItemTypeTariff,
			CategoryID:    cat.ID,
			ProductLineID: nil, // Invariant non-inventory untuk item tarif
			IsActive:      true,
			CreatedAt:     now,
			CreatedBy:     catalogSeederActor,
			UpdatedAt:     now,
			UpdatedBy:     catalogSeederActor,
		}
		tariff := ItemTariff{
			ItemID:     itemID,
			NameAlias:  spec.NameAlias,
			ChargeType: spec.ChargeType,
			Notes:      spec.Notes,
			CreatedAt:  now,
			CreatedBy:  catalogSeederActor,
			UpdatedAt:  now,
			UpdatedBy:  catalogSeederActor,
		}
		unit := ItemUnit{
			ID:               uuid.NewV7().String(),
			ItemID:           itemID,
			UnitName:         baseUnitName,
			ConversionFactor: 1.0,
			IsBaseUnit:       true,
			IsPurchaseUnit:   false,
			IsDispenseUnit:   true,
			CreatedAt:        now,
			CreatedBy:        catalogSeederActor,
			UpdatedAt:        now,
			UpdatedBy:        catalogSeederActor,
		}

		if err := tx.Create(&baseItem).Error; err != nil {
			return fmt.Errorf("gagal membuat item tarif %s: %w", spec.Code, err)
		}
		if err := tx.Create(&tariff).Error; err != nil {
			return fmt.Errorf("gagal membuat detail tarif %s: %w", spec.Code, err)
		}
		if err := tx.Create(&unit).Error; err != nil {
			return fmt.Errorf("gagal membuat satuan %s untuk item tarif %s: %w", baseUnitName, spec.Code, err)
		}
		created++
	}

	log.Printf("[SEEDER] Item Tarif (TARIFF): %d dibuat, %d sudah ada (total %d).\n", created, existing, len(DefaultTariffItems))
	return nil
}
