package storage

import (
	"strings"
	"testing"
	"unicode/utf8"

	"hosim-go/pkg/enums"
)

func TestSeedStorages_NilDB(t *testing.T) {
	if err := SeedStorages(nil); err == nil {
		t.Fatal("expected error when db is nil, got nil")
	}
}

func TestVirtualTransitStorageName(t *testing.T) {
	if strings.TrimSpace(VirtualTransitStorageName) == "" {
		t.Fatal("VirtualTransitStorageName tidak boleh kosong")
	}
	if utf8.RuneCountInString(VirtualTransitStorageName) > maxStorageTextLen {
		t.Fatalf("VirtualTransitStorageName melebihi %d karakter", maxStorageTextLen)
	}
}

func TestResolveServiceUnitParentID(t *testing.T) {
	const (
		centralMed    = "central-med"
		centralNonMed = "central-nonmed"
		depoRajal     = "depo-rajal"
		depoRanap     = "depo-ranap"
	)

	tests := []struct {
		name     string
		unitType enums.ServiceUnitType
		deptType enums.DepartementType
		want     string
	}{
		{
			name:     "nonmedical under inpatient dept still routes to central non-medical",
			unitType: enums.ServiceUnitNonMedical,
			deptType: enums.DepartementTypeInpatient,
			want:     centralNonMed,
		},
		{
			name:     "nonmedical under outpatient dept routes to central non-medical",
			unitType: enums.ServiceUnitNonMedical,
			deptType: enums.DepartementTypeOutpatient,
			want:     centralNonMed,
		},
		{
			name:     "nonmedical with empty dept routes to central non-medical",
			unitType: enums.ServiceUnitNonMedical,
			deptType: "",
			want:     centralNonMed,
		},
		{
			name:     "medical inpatient unit routes to depo rawat inap",
			unitType: enums.ServiceUnitMedical,
			deptType: enums.DepartementTypeInpatient,
			want:     depoRanap,
		},
		{
			name:     "medical outpatient unit routes to depo rawat jalan",
			unitType: enums.ServiceUnitMedical,
			deptType: enums.DepartementTypeOutpatient,
			want:     depoRajal,
		},
		{
			name:     "medical emergency unit routes to central medical",
			unitType: enums.ServiceUnitMedical,
			deptType: enums.DepartementTypeEmergency,
			want:     centralMed,
		},
		{
			name:     "medical diagnostic unit routes to central medical",
			unitType: enums.ServiceUnitMedical,
			deptType: enums.DepartementTypeDiagnostic,
			want:     centralMed,
		},
		{
			name:     "medical MCU unit routes to central medical",
			unitType: enums.ServiceUnitMedical,
			deptType: enums.DepartementTypeMCU,
			want:     centralMed,
		},
		{
			name:     "medical other unit routes to central medical",
			unitType: enums.ServiceUnitMedical,
			deptType: enums.DepartementTypeOther,
			want:     centralMed,
		},
		{
			name:     "medical empty dept routes to central medical",
			unitType: enums.ServiceUnitMedical,
			deptType: "",
			want:     centralMed,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := resolveServiceUnitParentID(tc.unitType, tc.deptType, centralMed, centralNonMed, depoRajal, depoRanap)
			if got != tc.want {
				t.Fatalf("resolveServiceUnitParentID(%q, %q) = %q, want %q", tc.unitType, tc.deptType, got, tc.want)
			}
		})
	}
}

func TestBuildServiceUnitStorageName(t *testing.T) {
	tests := []struct {
		name     string
		unitName string
		unitCode string
		want     string
		maxRunes int
	}{
		{
			name:     "standard unit name gets Storage prefix",
			unitName: "Poli Penyakit Dalam",
			unitCode: "",
			want:     "Storage Poli Penyakit Dalam",
		},
		{
			name:     "existing Storage prefix is preserved without duplication",
			unitName: "  storage IGD Utama  ",
			unitCode: "",
			want:     "storage IGD Utama",
		},
		{
			name:     "disambiguation appends unit code",
			unitName: "Poli Umum",
			unitCode: "POLI-01",
			want:     "Storage Poli Umum (POLI-01)",
		},
		{
			name:     "long name truncates cleanly to 150 runes including code suffix",
			unitName: strings.Repeat("A", 180),
			unitCode: "UNIT-99",
			maxRunes: maxStorageTextLen,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := buildServiceUnitStorageName(tc.unitName, tc.unitCode)
			if tc.want != "" && got != tc.want {
				t.Fatalf("buildServiceUnitStorageName(%q, %q) = %q, want %q", tc.unitName, tc.unitCode, got, tc.want)
			}
			if tc.maxRunes > 0 {
				if cnt := utf8.RuneCountInString(got); cnt != tc.maxRunes {
					t.Fatalf("rune length = %d, want %d (value=%q)", cnt, tc.maxRunes, got)
				}
				if !strings.HasSuffix(got, " (UNIT-99)") {
					t.Fatalf("expected truncated name to preserve code suffix, got %q", got)
				}
			}
		})
	}
}

func TestBuildServiceUnitStorageLocation(t *testing.T) {
	addr := "  Gedung Rawat Jalan Lt. 2 Sayap Timur  "
	blank := "   "
	longAddr := strings.Repeat("L", 200)

	tests := []struct {
		name     string
		unitName string
		address  *string
		want     string
		maxRunes int
	}{
		{
			name:     "uses trimmed address when present",
			unitName: "Poli Anak",
			address:  &addr,
			want:     "Gedung Rawat Jalan Lt. 2 Sayap Timur",
		},
		{
			name:     "falls back to unit name when address is nil",
			unitName: "IGD",
			address:  nil,
			want:     "Unit Layanan IGD",
		},
		{
			name:     "falls back to unit name when address is blank",
			unitName: "Ruang Mawar",
			address:  &blank,
			want:     "Unit Layanan Ruang Mawar",
		},
		{
			name:     "truncates location over 150 runes",
			unitName: "ICU",
			address:  &longAddr,
			maxRunes: maxStorageTextLen,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := buildServiceUnitStorageLocation(tc.unitName, tc.address)
			if tc.want != "" && got != tc.want {
				t.Fatalf("buildServiceUnitStorageLocation(%q) = %q, want %q", tc.unitName, got, tc.want)
			}
			if tc.maxRunes > 0 && utf8.RuneCountInString(got) > tc.maxRunes {
				t.Fatalf("rune length %d exceeded %d", utf8.RuneCountInString(got), tc.maxRunes)
			}
		})
	}
}
