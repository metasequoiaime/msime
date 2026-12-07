// SPDX-License-Identifier: GPL-3.0-only

package command

import (
	"testing"

	"msime/core/input/datetime"
)

func queryNow() datetime.LocalDateTime {
	return datetime.LocalDateTime{Year: 2026, Month: 10, Day: 1, Weekday: 4, Hour: 9, Minute: 5, Second: 7}
}

func TestQueryBuiltinsUsesDateTimeOwner(t *testing.T) {
	rows := Query("rq", queryNow(), nil)
	if len(rows) != 20 || rows[0].Text != "2026年10月1日" || rows[0].Code != "rq" || rows[0].Source != SourceGenerated {
		t.Fatalf("rows = %#v", rows)
	}
	rows = Query("ri", queryNow(), nil)
	if len(rows) != 1 || rows[0].Text != "2026年10月1日" || rows[0].Code != "riqi" {
		t.Fatalf("prefix rows = %#v", rows)
	}
}

func TestQueryTranslationAndTablePrefixBoundaries(t *testing.T) {
	rows := Query("fyhello'world", queryNow(), nil)
	if len(rows) != 1 || rows[0].Text != "hello world" || rows[0].Code != "fy" {
		t.Fatalf("translation rows = %#v", rows)
	}
	table := []CommandTableEntry{{Trigger: "fyhello", Title: "问候"}}
	if rows := Query("fyhello", queryNow(), table); len(rows) != 0 {
		t.Fatalf("table prefix rows = %#v", rows)
	}
	if rows := Query("r", queryNow(), []CommandTableEntry{{Trigger: "rqx"}}); len(rows) != 0 {
		t.Fatalf("table conflict rows = %#v", rows)
	}
}
