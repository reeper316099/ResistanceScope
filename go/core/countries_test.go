package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCountryData(t *testing.T) {
	if len(NumericToISO3) < 170 {
		t.Errorf("only %d polygon ids mapped", len(NumericToISO3))
	}
	for num, iso := range NumericToISO3 {
		if ISO3Names[iso] == "" {
			t.Errorf("polygon %s -> %s has no display name", num, iso)
		}
	}
	if NumericToISO3["840"] != "USA" || NumericToISO3["826"] != "GBR" || NumericToISO3["792"] != "TUR" || ISO3Names["DEU"] != "Germany" {
		t.Error("spot checks")
	}
	if CountryName("DEU") != "Germany" || CountryName("ZZZ") != "ZZZ" {
		t.Error("CountryName")
	}
}

func TestEveryCountryInRealDataHasAName(t *testing.T) {
	dir := filepath.Join("..", "..", "data")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("data/ not found")
	}
	all, err := NewStore(os.DirFS(dir)).AllOrganisms()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range all.Shards {
		for iso := range s.ByCountry {
			if ISO3Names[iso] == "" {
				t.Errorf("no display name for %s", iso)
			}
		}
	}
}
