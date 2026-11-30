package vocabulary

import "testing"

func TestParseWordbookImportSupportsCSVQuotesAndTSV(t *testing.T) {
	report, err := ParseWordbookImport("# 合成\nalpha,/a/,\"释义,扩展\"\nbeta,,第二条\n", MaxImportBytes)
	if err != nil || len(report.Entries) != 2 || report.Entries[0].Meaning != "释义,扩展" || report.Entries[1].Meaning != "第二条" {
		t.Fatalf("report = %+v, err=%v", report, err)
	}
	tsv, err := ParseWordbookImport("alpha\t释义\nbeta\t第二条\n", MaxImportBytes)
	if err != nil || len(tsv.Entries) != 2 || tsv.Entries[1].Meaning != "第二条" {
		t.Fatalf("tsv = %+v, err=%v", tsv, err)
	}
}

func TestParseWordbookImportReportsBadRowsWithoutEchoingThem(t *testing.T) {
	report, err := ParseWordbookImport("alpha\t释义\nalpha\t重复\n\t缺词\n", MaxImportBytes)
	if err != nil || len(report.Entries) != 1 || report.Failed != 2 || len(report.FirstFailures) != 2 || report.FirstFailures[0].Issue != ImportDuplicate || report.FirstFailures[1].Issue != ImportEmptyWord {
		t.Fatalf("report = %+v, err=%v", report, err)
	}
}
