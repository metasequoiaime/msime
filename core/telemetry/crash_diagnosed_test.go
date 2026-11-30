package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"
)

func TestRecordDiagnosedCrashClaimsTheNewestSessionForItsProcess(t *testing.T) {
	directory := t.TempDir()
	started, err := Begin(BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true}, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := RecordDiagnosedCrash(DiagnosedCrashRequest{Directory: directory, PID: uint32Ref(uint32(os.Getpid())), Message: "synthetic diagnostic", Stack: "module.so+0x12"})
	if err != nil || !recorded {
		t.Fatalf("record diagnosed = %v, err=%v", recorded, err)
	}
	path := filepath.Join(directory, crashDirectory, started.SessionID+".crash")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("session crash record = %v", err)
	}
	recorded, err = RecordDiagnosedCrash(DiagnosedCrashRequest{Directory: directory, PID: uint32Ref(uint32(os.Getpid())), Message: "synthetic duplicate"})
	if err != nil || recorded {
		t.Fatalf("duplicate diagnosed = %v, err=%v", recorded, err)
	}
}

func TestRecordDiagnosedCrashUsesStableDiagnosticIdentity(t *testing.T) {
	directory := t.TempDir()
	identity := "synthetic-diagnostic-id"
	recorded, err := RecordDiagnosedCrash(DiagnosedCrashRequest{Directory: directory, OutsideSession: true, DiagnosticID: &identity, Message: "synthetic diagnostic"})
	if err != nil || !recorded {
		t.Fatalf("record diagnosed = %v, err=%v", recorded, err)
	}
	recorded, err = RecordDiagnosedCrash(DiagnosedCrashRequest{Directory: directory, OutsideSession: true, DiagnosticID: &identity, Message: "synthetic duplicate"})
	if err != nil || recorded {
		t.Fatalf("duplicate diagnosed = %v, err=%v", recorded, err)
	}
	names, err := os.ReadDir(filepath.Join(directory, crashDirectory))
	if err != nil || len(names) != 1 || !strings.HasSuffix(names[0].Name(), ".crash") {
		t.Fatalf("diagnostic records = %+v, err=%v", names, err)
	}
}

func TestRecordDiagnosedCaptureBindsConsentEpochInHeader(t *testing.T) {
	directory := t.TempDir()
	epoch := uuid.New().String()
	request := BeginRequest{Directory: directory, Platform: "linux", Version: "1.2.3", Component: "input", Enabled: true, ConsentEpoch: epoch}
	started, err := Begin(request, time.Unix(1_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := RecordDiagnosedCapture(DiagnosedCaptureRequest{Directory: directory, Capture: started.SessionID, CrashRecordHeader: strings.Replace(started.CrashRecordHeader, epoch, strings.ToUpper(epoch), 1), ConsentEpoch: strings.ToUpper(epoch), Message: "synthetic diagnostic"})
	if err != nil || !recorded {
		t.Fatalf("record capture = %v, err=%v", recorded, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, crashDirectory, started.SessionID+".crash"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"consent_epoch":"`+epoch+`"`) {
		t.Fatalf("capture header = %q", data)
	}
	header, _, _ := strings.Cut(string(data), "\n")
	var context crashContext
	if err := json.Unmarshal([]byte(strings.TrimPrefix(header, crashRecordPrefix)), &context); err != nil || context.ConsentEpoch == nil || *context.ConsentEpoch != epoch {
		t.Fatalf("capture context = %+v, err=%v", context, err)
	}
}

func uint32Ref(value uint32) *uint32 { return &value }
