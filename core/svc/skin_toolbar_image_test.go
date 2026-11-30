package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestSkinToolbarImageLayoutUsesFlowAndFiltersButtons(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	skinToolbarImageRegister(c, &Deps{})
	request := `{"toolbar":{"image":"toolbar.png","imageWidthDip":20,"imageHeightDip":10,"buttonDefaults":{"widthDip":10,"heightDip":8,"iconSizeDip":4,"background":"bg.png"},"buttonFlow":{"xDip":1,"yDip":2,"direction":"horizontal","gapDip":1},"buttons":{"status":{"images":{"cn":"status.png"}},"settings":{"visible":false}}},"shown":[["status","cn"] , ["settings",""] , ["missing",""]]}`
	raw, err := c.Call(context.Background(), "skin_toolbar_image_layout", []byte(request))
	if err != nil || !containsJSON(raw, `"widthDip":20`) || !containsJSON(raw, `"key":"status"`) || containsJSON(raw, `"key":"settings"`) {
		t.Fatalf("layout=%s err=%v", raw, err)
	}
}

func TestSkinToolbarImageLayoutRejectsInvalidImage(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	skinToolbarImageRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "skin_toolbar_image_layout", []byte(`{"toolbar":{"image":"toolbar.jpg","imageWidthDip":20,"imageHeightDip":10,"buttons":{}},"shown":[]}`))
	if err != nil || string(raw) != `{"error":"invalid toolbar image layout","ok":false}` {
		t.Fatalf("response=%s err=%v", raw, err)
	}
}
