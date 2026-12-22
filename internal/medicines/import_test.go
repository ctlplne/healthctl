package medicines

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestStagedImport(t *testing.T) {
	p := Fixture.pack
	p.Products = nil
	metadata, _ := json.Marshal(p)
	header := "id,brand,aliases,form,code,ingredients\n"
	row := "abc,Example One,Demo only,tablet,synthetic,Demo Lime:2:mg|Demo Blue:5:mg\n"
	for _, v := range []string{header, header + row + row, header + strings.Replace(row, "2:mg", "2mg", 1), header + strings.Replace(row, "2:mg", "0:mg", 1), header + strings.Replace(row, "2:mg", "~1:mg", 1)} {
		if _, err := Import(bytes.NewReader(metadata), strings.NewReader(v)); err == nil {
			t.Fatal("invalid import succeeded")
		}
	}
	data, err := Import(bytes.NewReader(metadata), strings.NewReader(header+row))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	m := cat.Match("example one")
	if len(m) != 1 || m[0].Ingredients[0].Name != "demo lime" || m[0].SourceRow != 2 {
		t.Fatal(m)
	}
	alt, _ := Load(append(data, ' '))
	if _, err := alt.Choose("example one", m[0].Choice, "user"); err == nil {
		t.Fatal("wrong hash")
	}
	p.Source.License = ""
	metadata, _ = json.Marshal(p)
	if _, err := Import(bytes.NewReader(metadata), strings.NewReader(header+row)); err == nil {
		t.Fatal("absent license")
	}
}
