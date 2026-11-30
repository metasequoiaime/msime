package svc

import (
	"context"
	"testing"

	"msime/core/netx"
	"msime/core/wire"
)

func TestCloudClipboardWebDAVProbeValidatesBeforeNetwork(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudClipboardWebDAVProbeRegister(c, &Deps{})

	for _, params := range []string{
		`{"url":"https://dav.example.test","username":"synthetic","password":"synthetic","extra":true}`,
		`{"url":"https://dav.example.test","username":"synthetic","password":"synthetic","directory":"relative"}`,
	} {
		raw, err := c.Call(context.Background(), "cloud_clipboard_webdav_probe", []byte(params))
		if err != nil || string(raw) != `{"error":"invalid_cloud_clipboard","ok":false}` {
			t.Fatalf("invalid request = %s, err=%v", raw, err)
		}
	}
	raw, err := c.Call(context.Background(), "cloud_clipboard_webdav_probe", []byte(`{"url":"https://dav.example.test","username":"synthetic","password":"synthetic","directory":"/synthetic"}`))
	if err != nil || string(raw) != `{"error":"relay_unavailable","ok":false}` {
		t.Fatalf("missing network = %s, err=%v", raw, err)
	}
}

func TestCloudClipboardWebDAVProbeRejectsBoundsAndMissingNetwork(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudClipboardWebDAVProbeRegister(c, &Deps{})

	tooLarge := make([]byte, cloudClipboardWebDAVProbeRequestLimit+1)
	raw, err := c.Call(context.Background(), "cloud_clipboard_webdav_probe", tooLarge)
	if err != nil || string(raw) != `{"error":"invalid_cloud_clipboard","ok":false}` {
		t.Fatalf("oversized request = %s, err=%v", raw, err)
	}
	raw, err = c.Call(context.Background(), "cloud_clipboard_webdav_probe", []byte(`{"url":"https://dav.example.test","username":"synthetic","password":"synthetic"}`))
	if err != nil || string(raw) != `{"error":"relay_unavailable","ok":false}` {
		t.Fatalf("missing network = %s, err=%v", raw, err)
	}
}

func TestCloudClipboardWebDAVProbeUsesGoNetworkWhenAvailable(t *testing.T) {
	network := netx.NewService(netx.Options{})
	c := wire.New(wire.Options{})
	defer c.Close()
	cloudClipboardWebDAVProbeRegister(c, &Deps{Network: network})

	raw, err := c.Call(context.Background(), "cloud_clipboard_webdav_probe", []byte(`{"url":"http://dav.example.test/dav","username":"synthetic","password":"synthetic"}`))
	if err != nil || string(raw) != `{"error":"relay_not_configured","ok":false}` {
		t.Fatalf("Go network route = %s, err=%v", raw, err)
	}
}
