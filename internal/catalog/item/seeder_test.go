package item

import (
	"strings"
	"testing"
	"unicode/utf8"

	"hosim-go/pkg/enums"
)

func TestSeeders_NilDB(t *testing.T) {
	funcs := []struct {
		name string
		fn   func() error
	}{
		{"SeedItemCategories", func() error { return SeedItemCategories(nil) }},
		{"SeedItemProductLines", func() error { return SeedItemProductLines(nil) }},
		{"SeedCatalogMasterData", func() error { return SeedCatalogMasterData(nil) }},
		{"SeedCatalogItems", func() error { return SeedCatalogItems(nil) }},
		{"SeedMedicationItems", func() error { return SeedMedicationItems(nil) }},
		{"SeedGeneralItems", func() error { return SeedGeneralItems(nil) }},
		{"SeedTariffItems", func() error { return SeedTariffItems(nil) }},
	}

	for _, tc := range funcs {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.fn(); err == nil {
				t.Fatalf("%s(nil) expected error, got nil", tc.name)
			}
		})
	}
}

func TestDefaultCatalogItems_MinimumCounts(t *testing.T) {
	if got := len(DefaultMedicationItems); got < 20 {
		t.Fatalf("DefaultMedicationItems count = %d, want >= 20", got)
	}
	if got := len(DefaultGeneralItems); got < 20 {
		t.Fatalf("DefaultGeneralItems count = %d, want >= 20", got)
	}
	if got := len(DefaultTariffItems); got < 20 {
		t.Fatalf("DefaultTariffItems count = %d, want >= 20", got)
	}
}

func assertMaxRunesPtr(t *testing.T, itemCode, field string, val *string, max int) {
	t.Helper()
	if val == nil {
		return
	}
	if n := utf8.RuneCountInString(*val); n > max {
		t.Errorf("item %s field %s rune length = %d, exceeds %d (%q)", itemCode, field, n, max, *val)
	}
}

func validateUnits(t *testing.T, itemCode string, units []UnitSeedSpec) {
	t.Helper()
	if len(units) == 0 {
		t.Errorf("item %s must have at least 1 unit", itemCode)
		return
	}

	baseCount := 0
	seenNames := make(map[string]bool, len(units))
	for _, u := range units {
		name := strings.TrimSpace(u.UnitName)
		if name == "" {
			t.Errorf("item %s has empty unit name", itemCode)
			continue
		}
		if utf8.RuneCountInString(name) > 50 {
			t.Errorf("item %s unit %q exceeds 50 chars", itemCode, name)
		}
		lower := strings.ToLower(name)
		if seenNames[lower] {
			t.Errorf("item %s has duplicate unit name %q", itemCode, name)
		}
		seenNames[lower] = true

		if u.ConversionFactor <= 0 {
			t.Errorf("item %s unit %q has non-positive conversion factor %v", itemCode, name, u.ConversionFactor)
		}
		if u.IsBaseUnit {
			baseCount++
			if u.ConversionFactor != 1 {
				t.Errorf("item %s base unit %q has conversion factor %v, want 1", itemCode, name, u.ConversionFactor)
			}
		}
	}

	if baseCount != 1 {
		t.Errorf("item %s has %d base units, want exactly 1", itemCode, baseCount)
	}
}

func TestDefaultCatalogItems_Integrity(t *testing.T) {
	categoriesByCode := make(map[string]ItemCategory, len(DefaultItemCategories))
	for _, cat := range DefaultItemCategories {
		categoriesByCode[cat.Code] = cat
	}

	productLinesByCode := make(map[string]bool, len(DefaultItemProductLines))
	for _, pl := range DefaultItemProductLines {
		productLinesByCode[pl.Code] = true
	}

	seenCodes := make(map[string]bool, len(DefaultMedicationItems)+len(DefaultGeneralItems)+len(DefaultTariffItems))
	coveredCategories := make(map[string]int)

	// Validate Medication items
	for _, m := range DefaultMedicationItems {
		code := strings.TrimSpace(m.Code)
		if code == "" || utf8.RuneCountInString(code) > 50 {
			t.Errorf("invalid medication code %q", m.Code)
		}
		if seenCodes[code] {
			t.Errorf("duplicate item code %q", code)
		}
		seenCodes[code] = true

		if strings.TrimSpace(m.Name) == "" || utf8.RuneCountInString(m.Name) > 200 {
			t.Errorf("medication %s invalid name length: %q", code, m.Name)
		}
		assertMaxRunesPtr(t, code, "GenericName", m.GenericName, 200)
		assertMaxRunesPtr(t, code, "KFACode", m.KFACode, 50)
		assertMaxRunesPtr(t, code, "BPOMNIE", m.BPOMNIE, 50)
		assertMaxRunesPtr(t, code, "DosageForm", m.DosageForm, 50)
		assertMaxRunesPtr(t, code, "StrengthAmount", m.StrengthAmount, 50)
		assertMaxRunesPtr(t, code, "StrengthUnit", m.StrengthUnit, 20)
		assertMaxRunesPtr(t, code, "DefaultRoute", m.DefaultRoute, 50)
		assertMaxRunesPtr(t, code, "StorageTemperature", m.StorageTemperature, 50)

		cat, ok := categoriesByCode[m.CategoryCode]
		if !ok {
			t.Errorf("medication %s references unknown category %q", code, m.CategoryCode)
		} else if cat.ItemType != enums.ItemTypeMedication {
			t.Errorf("medication %s category %q has type %s, want MEDICATION", code, m.CategoryCode, cat.ItemType)
		}
		coveredCategories[m.CategoryCode]++

		if !productLinesByCode[m.ProductLineCode] {
			t.Errorf("medication %s references unknown product line %q", code, m.ProductLineCode)
		}
		if !m.MedicationType.IsValid() {
			t.Errorf("medication %s has invalid MedicationType %q", code, m.MedicationType)
		}
		validateUnits(t, code, m.Units)
	}

	// Validate General items
	for _, g := range DefaultGeneralItems {
		code := strings.TrimSpace(g.Code)
		if code == "" || utf8.RuneCountInString(code) > 50 {
			t.Errorf("invalid general code %q", g.Code)
		}
		if seenCodes[code] {
			t.Errorf("duplicate item code %q", code)
		}
		seenCodes[code] = true

		if strings.TrimSpace(g.Name) == "" || utf8.RuneCountInString(g.Name) > 200 {
			t.Errorf("general %s invalid name length: %q", code, g.Name)
		}
		assertMaxRunesPtr(t, code, "GenericName", g.GenericName, 200)

		cat, ok := categoriesByCode[g.CategoryCode]
		if !ok {
			t.Errorf("general %s references unknown category %q", code, g.CategoryCode)
		} else if cat.ItemType != enums.ItemTypeGeneral {
			t.Errorf("general %s category %q has type %s, want GENERAL", code, g.CategoryCode, cat.ItemType)
		}
		coveredCategories[g.CategoryCode]++

		if !productLinesByCode[g.ProductLineCode] {
			t.Errorf("general %s references unknown product line %q", code, g.ProductLineCode)
		}
		if !g.GeneralType.IsValid() {
			t.Errorf("general %s has invalid GeneralType %q", code, g.GeneralType)
		}
		if g.IsCSSDItem {
			if g.SterilizationMethod == nil || !g.SterilizationMethod.IsValid() {
				t.Errorf("CSSD general item %s must have a valid SterilizationMethod", code)
			}
		} else if g.SterilizationMethod != nil {
			t.Errorf("non-CSSD general item %s must have nil SterilizationMethod, got %v", code, *g.SterilizationMethod)
		}
		validateUnits(t, code, g.Units)
	}

	// Validate Tariff items
	for _, tr := range DefaultTariffItems {
		code := strings.TrimSpace(tr.Code)
		if code == "" || utf8.RuneCountInString(code) > 50 {
			t.Errorf("invalid tariff code %q", tr.Code)
		}
		if seenCodes[code] {
			t.Errorf("duplicate item code %q", code)
		}
		seenCodes[code] = true

		if strings.TrimSpace(tr.Name) == "" || utf8.RuneCountInString(tr.Name) > 200 {
			t.Errorf("tariff %s invalid name length: %q", code, tr.Name)
		}
		assertMaxRunesPtr(t, code, "NameAlias", tr.NameAlias, 200)

		cat, ok := categoriesByCode[tr.CategoryCode]
		if !ok {
			t.Errorf("tariff %s references unknown category %q", code, tr.CategoryCode)
		} else if cat.ItemType != enums.ItemTypeTariff {
			t.Errorf("tariff %s category %q has type %s, want TARIFF", code, tr.CategoryCode, cat.ItemType)
		}
		coveredCategories[tr.CategoryCode]++

		if !tr.ChargeType.IsValid() {
			t.Errorf("tariff %s has invalid ChargeType %q", code, tr.ChargeType)
		}
		if strings.TrimSpace(tr.BaseUnitName) == "" || utf8.RuneCountInString(tr.BaseUnitName) > 50 {
			t.Errorf("tariff %s invalid BaseUnitName %q", code, tr.BaseUnitName)
		}
	}

	// Ensure every MEDICATION, GENERAL, and TARIFF default category is covered
	for _, cat := range DefaultItemCategories {
		switch cat.ItemType {
		case enums.ItemTypeMedication, enums.ItemTypeGeneral, enums.ItemTypeTariff:
			if coveredCategories[cat.Code] == 0 {
				t.Errorf("default category %s (%s) has no seeded items", cat.Code, cat.ItemType)
			}
		}
	}
}
