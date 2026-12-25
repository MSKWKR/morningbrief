package cwa

import "testing"

func TestAllCities(t *testing.T) {
	cities := AllCities()
	if len(cities) != len(threeDayDatasets) {
		t.Fatalf("got %d cities, want %d", len(cities), len(threeDayDatasets))
	}

	seenCities := make(map[string]bool, len(cities))
	totalDistricts := 0
	for _, c := range cities {
		if seenCities[c.City] {
			t.Errorf("duplicate city %q", c.City)
		}
		seenCities[c.City] = true

		if _, err := DatasetForCity(c.City); err != nil {
			t.Errorf("DatasetForCity(%q) failed: %v", c.City, err)
		}
		if len(c.Districts) == 0 {
			t.Errorf("city %q has no districts", c.City)
		}

		seenDistricts := make(map[string]bool, len(c.Districts))
		for _, d := range c.Districts {
			if d == "" {
				t.Errorf("city %q has empty district", c.City)
			}
			if seenDistricts[d] {
				t.Errorf("city %q has duplicate district %q", c.City, d)
			}
			seenDistricts[d] = true
			if !IsValidPlace(c.City, d) {
				t.Errorf("IsValidPlace(%q, %q) = false, want true", c.City, d)
			}
		}
		totalDistricts += len(c.Districts)
	}

	if totalDistricts != 368 {
		t.Errorf("got %d total districts, want 368", totalDistricts)
	}

	// Verify callers cannot mutate internal state via AllCities().
	cities[0].Districts[0] = "MUTATED"
	if AllCities()[0].Districts[0] == "MUTATED" {
		t.Error("AllCities() returned shared slice backing array")
	}
}

func TestDistrictsForCityAndIsValidPlace(t *testing.T) {
	for _, city := range []string{"臺北市", "台北市", " 台北市 "} {
		ds := DistrictsForCity(city)
		if len(ds) != 12 {
			t.Errorf("DistrictsForCity(%q) len = %d, want 12", city, len(ds))
		}
	}
	if ds := DistrictsForCity("不存在市"); ds != nil {
		t.Errorf("DistrictsForCity(unknown) = %v, want nil", ds)
	}

	// Verify callers cannot mutate internal state via DistrictsForCity().
	ds := DistrictsForCity("臺北市")
	ds[0] = "MUTATED"
	if DistrictsForCity("臺北市")[0] == "MUTATED" {
		t.Error("DistrictsForCity() returned shared slice backing array")
	}

	cases := []struct {
		city     string
		district string
		want     bool
	}{
		{"臺北市", "內湖區", true},
		{"台北市", "內湖區", true},
		{"臺中市", "西屯區", true},
		{"台中市", "西屯區", true},
		{"臺南市", "中西區", true},
		{"台南市", "中西區", true},
		{"臺東縣", "臺東市", true},
		{"台東縣", "台東市", true},
		{"台東縣", "臺東市", true},
		{"雲林縣", "台西鄉", true},
		{"雲林縣", "臺西鄉", true},
		{"屏東縣", "霧台鄉", true},
		{"屏東縣", "霧臺鄉", true},
		{" 台北市 ", " 內湖區 ", true},
		{"臺北市", "板橋區", false},
		{"新北市", "內湖區", false},
		{"臺北市", "", false},
		{"", "內湖區", false},
		{"不存在縣", "中正區", false},
	}
	for _, tc := range cases {
		if got := IsValidPlace(tc.city, tc.district); got != tc.want {
			t.Errorf("IsValidPlace(%q, %q) = %v, want %v", tc.city, tc.district, got, tc.want)
		}
	}
}
