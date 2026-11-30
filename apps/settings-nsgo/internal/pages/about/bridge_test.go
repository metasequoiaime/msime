//go:build bridge

package about_test

// The support pages' methods against the real core through crates/host-bridge: their descriptions, and the app version support.app_info reports.

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/about"
	"msime/settings-nsgo/internal/pages/about/appinfo"
	"msime/settings-nsgo/internal/rust"
)

type serial struct{ ch chan func() }

func (s *serial) Post(fn func()) { s.ch <- fn }

func bridgeClient(t *testing.T) *rust.Client {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	graph := &serial{ch: make(chan func(), 64)}
	go func() {
		for fn := range graph.ch {
			fn()
		}
	}()
	t.Cleanup(func() { close(graph.ch) })
	c, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: graph, PollWait: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestTheSupportMethodsAreDescribedAsThePagesCallThem(t *testing.T) {
	c := bridgeClient(t)
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	if err := rust.CheckMethods(c.Describe(),
		rust.Spec{Name: about.MethodUpdateCheck, Args: request, Job: rust.JobAllowed},
		rust.Spec{Name: about.MethodUpdatePending, Args: request},
		rust.Spec{Name: about.MethodNotices, Args: request, Job: rust.JobAllowed},
		rust.Spec{Name: about.MethodNoticeDismiss, Args: request},
		rust.Spec{Name: "account", Args: request},
		rust.Spec{Name: "export_settings", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}},
		rust.Spec{Name: "import_settings", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}, {Name: "expected_revision", Enc: rust.EncU64}, {Name: "document", Enc: rust.EncText}}},
		rust.Spec{Name: appinfo.MethodAppInfo},
	); err != nil {
		t.Fatal(err)
	}
	app, err := appinfo.LoadApp(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if app.Version == "" || app.Version == appinfo.FallbackVersion {
		t.Errorf("support.app_info reports %+v, not the platform's release version", app)
	}
}
