// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"errors"
	"os"
	"testing"
)

func TestBuildInfoOlderABIReportsUnknown(t *testing.T) {
	old := &Library{abi: 1<<16 | 15, path: "synthetic-old"}
	if _, err := old.BuildInfo(); !errors.Is(err, StatusUnsupported) {
		t.Fatalf("old build info: %v", err)
	}
}

func TestBuildInfoRealLibrary(t *testing.T) {
	info, err := library(t).BuildInfo()
	if errors.Is(err, StatusUnsupported) && os.Getenv("MSIME_REQUIRE_BUILD_INFO") != "1" {
		t.Skip("库早于 ABI 1.16")
	}
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("MSIME_EXPECT_DEBUG_ASSERTIONS") == "1" && !info.DebugAssertions {
		t.Fatal("debug assertion flag differs from built library")
	}
	if os.Getenv("MSIME_REQUIRE_SCRIPT_VALIDATION") == "1" && !info.Scripts {
		t.Fatal("script feature differs from built library")
	}
}
