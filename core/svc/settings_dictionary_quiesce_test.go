package svc

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"msime/core/dictionary/quiesce"
)

// 这些是 QuiescedHosts::run_within 在设置页的落地（settings_dictionary_quiesce.go，quiesce.rs:304-414）：只有词库忙才挂租约并重试，租约每个请求之前续期、close 时撤销，announce 只在第一次挂上时跑。

type settingsDictionaryTestRelease struct {
	publishes int
	asks      int
	releases  int
}

func (release *settingsDictionaryTestRelease) publish() error { release.publishes++; return nil }

func (release *settingsDictionaryTestRelease) askServerAgain() error { release.asks++; return nil }

func (release *settingsDictionaryTestRelease) release() { release.releases++ }

// settingsDictionaryTestUserData 是租约所在的用户数据目录：临时目录解析掉符号链接，租约文件按绝对路径落盘。
func settingsDictionaryTestUserData(t *testing.T) string {
	t.Helper()
	directory, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return directory
}

func TestSettingsDictionaryABusyWriteWaitsUnderALeaseAndLetsGoAfter(t *testing.T) {
	userData := settingsDictionaryTestUserData(t)
	announces := 0
	hosts := newDictionaryHosts(userData, func() { announces++ })
	calls := 0
	value, reason := hosts.run(func() (json.RawMessage, string) {
		calls++
		if calls == 1 {
			return nil, settingsDictionaryBusy
		}
		return json.RawMessage(`{"ok":true,"value":{"applied":true}}`), ""
	})
	if reason != "" || string(value) != `{"ok":true,"value":{"applied":true}}` {
		t.Fatalf("value %s, reason %q", value, reason)
	}
	if calls != 2 || announces != 1 {
		t.Fatalf("calls %d, announces %d", calls, announces)
	}
	if hosts.release == nil {
		t.Fatal("no lease was taken")
	}
	if !quiesce.Live(userData, time.Now()) {
		t.Fatal("the lease is not live during the action")
	}
	hosts.close()
	if quiesce.Live(userData, time.Now()) {
		t.Fatal("the lease survived the action")
	}
}

func TestSettingsDictionaryWithoutAUserDataDirectoryALeaseCannotHelp(t *testing.T) {
	for _, userData := range []string{"", "relative/user"} {
		hosts := newDictionaryHosts(userData, nil)
		if hosts.userData != "" {
			t.Fatalf("%q was taken as a lease directory", userData)
		}
		if _, reason := hosts.run(func() (json.RawMessage, string) { return nil, settingsDictionaryBusy }); reason != settingsDictionaryBusy {
			t.Fatalf("%q: reason %q", userData, reason)
		}
		if hosts.release != nil {
			t.Fatalf("%q: a lease was taken anyway", userData)
		}
	}
}

// TestSettingsDictionaryARefusalThatIsNotBusyIsNotRetried：别的原因是关于请求本身的，重试只会把同一个拒绝再做一遍。
func TestSettingsDictionaryARefusalThatIsNotBusyIsNotRetried(t *testing.T) {
	hosts := newDictionaryHosts(settingsDictionaryTestUserData(t), nil)
	calls := 0
	if _, reason := hosts.run(func() (json.RawMessage, string) {
		calls++
		return nil, "dictionary imported rejected"
	}); reason != "dictionary imported rejected" || calls != 1 {
		t.Fatalf("reason %q after %d calls", reason, calls)
	}
	if hosts.release != nil {
		t.Fatal("a refusal that is not busy took a lease")
	}
}

// TestSettingsDictionaryALeaseIsRenewedBeforeEveryLaterRequest：一次动作可以有好几个请求（分批导入），每个请求之前都续期，长的导入于是不会活过自己的过期时间。
func TestSettingsDictionaryALeaseIsRenewedBeforeEveryLaterRequest(t *testing.T) {
	hosts := newDictionaryHosts(settingsDictionaryTestUserData(t), nil)
	release := &settingsDictionaryTestRelease{}
	hosts.release = release
	attempt := func() (json.RawMessage, string) { return json.RawMessage("null"), "" }
	for index := 0; index < 3; index++ {
		if _, reason := hosts.run(attempt); reason != "" {
			t.Fatalf("request %d: reason %q", index, reason)
		}
	}
	if release.publishes != 3 {
		t.Fatalf("published %d times for three requests", release.publishes)
	}
	hosts.close()
	if release.releases != 1 || hosts.release != nil {
		t.Fatalf("released %d times", release.releases)
	}
}

// TestSettingsDictionaryARequestOutlivingTheLeaseIsRenewedWhileItRuns（#9918）：请求本身比租约还长时，执行期间也续期。
func TestSettingsDictionaryARequestOutlivingTheLeaseIsRenewedWhileItRuns(t *testing.T) {
	hosts := newDictionaryHosts(settingsDictionaryTestUserData(t), nil)
	release := &settingsDictionaryTestRelease{}
	hosts.release = release
	hosts.renewEvery = 10 * time.Millisecond
	_, reason := hosts.run(func() (json.RawMessage, string) {
		time.Sleep(60 * time.Millisecond)
		return json.RawMessage("null"), ""
	})
	if reason != "" {
		t.Fatalf("reason %q", reason)
	}
	if release.publishes <= 1 {
		t.Fatalf("published %d times during a 60 ms request", release.publishes)
	}
	hosts.close()
}

// TestSettingsDictionaryALeaseTheHostRefusesIsReportedAsBusy：写不下去的租约目录原样报词库忙，页面的错误码仍是 dictionary_busy。
func TestSettingsDictionaryALeaseTheHostRefusesIsReportedAsBusy(t *testing.T) {
	release, err := settingsDictionaryAcquireRelease(filepath.Join(settingsDictionaryTestUserData(t), "missing"))
	if err == nil || release != nil {
		t.Fatalf("a lease was taken in a directory that does not exist: %v", release)
	}
}
