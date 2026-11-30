package notices

import (
	"errors"
	"testing"
	"time"

	"msime/core/account"
)

func testNotice(id string) account.Notice {
	return account.Notice{ID: id, Title: "公告 " + id, Body: "**维护**通知", Targets: []string{"all"}, Channels: []string{"app"}, PublishedAt: "2026-10-01T03:00:00Z"}
}

func TestCurrentRefreshesOncePerMinuteAndKeepsCacheOnFetchFailure(t *testing.T) {
	directory := t.TempDir()
	base := time.Unix(1_790_856_000, 0)
	calls := 0
	fetch := func() ([]account.Notice, error) {
		calls++
		return []account.Notice{testNotice("1")}, nil
	}
	first, err := Current(directory, account.NoticeApp, "win", base, fetch)
	if err != nil || len(first) != 1 {
		t.Fatalf("first = %+v, err=%v", first, err)
	}
	cached, err := Current(directory, account.NoticeApp, "windows", base.Add(59*time.Second), func() ([]account.Notice, error) { return nil, errors.New("offline") })
	if err != nil || len(cached) != 1 || calls != 1 {
		t.Fatalf("cached = %+v, err=%v, calls=%d", cached, err, calls)
	}
	failed, err := Current(directory, account.NoticeApp, "windows", base.Add(61*time.Second), func() ([]account.Notice, error) { return nil, errors.New("offline") })
	if err != nil || len(failed) != 1 {
		t.Fatalf("failed refresh = %+v, err=%v", failed, err)
	}
}

func TestCurrentFetchesAfterAFeedChangeAtTheUnixEpoch(t *testing.T) {
	items, err := Current(t.TempDir(), account.NoticeApp, "windows", time.Unix(0, 0), func() ([]account.Notice, error) {
		return []account.Notice{testNotice("epoch")}, nil
	})
	if err != nil || len(items) != 1 || items[0].ID != "epoch" {
		t.Fatalf("items = %+v, err=%v", items, err)
	}
}

func TestDismissSharesCacheAndForgetsIDsAfterFeedRefresh(t *testing.T) {
	directory := t.TempDir()
	base := time.Unix(1_790_856_000, 0)
	if _, err := Current(directory, account.NoticeApp, "android", base, func() ([]account.Notice, error) { return []account.Notice{testNotice("1"), testNotice("2")}, nil }); err != nil {
		t.Fatal(err)
	}
	if err := Dismiss(directory, "2"); err != nil {
		t.Fatal(err)
	}
	shown, err := Current(directory, account.NoticeApp, "android", base.Add(time.Second), func() ([]account.Notice, error) { return nil, errors.New("offline") })
	if err != nil || len(shown) != 1 || shown[0].ID != "1" {
		t.Fatalf("shown = %+v, err=%v", shown, err)
	}
	if err := Dismiss(directory, "../bad"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("invalid dismissal = %v", err)
	}
}
