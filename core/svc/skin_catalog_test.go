package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestSkinCatalogRejectsRelativeDirectory(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	skinCatalogRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "skin_catalog", []byte(`"relative"`))
	if err != nil || string(raw) != `{"error":"skin directory must be absolute","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}
