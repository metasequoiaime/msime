package weburl

import (
	"reflect"
	"sync"
	"testing"
)

func TestQueryValuesPreserveFormDecodingAndDuplicates(t *testing.T) {
	u, err := Parse("https://example.test/?state=first&%73tate=second&empty&plus=a+b&semi=a;b&bad=%FF&invalid=%Q1&bom=%EF%BB%BFx")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name string
		want []string
	}{
		{"state", []string{"first", "second"}},
		{"empty", []string{""}},
		{"plus", []string{"a b"}},
		{"semi", []string{"a;b"}},
		{"bad", []string{"�"}},
		{"invalid", []string{"%Q1"}},
		{"bom", []string{"\ufeffx"}},
		{"absent", nil},
	} {
		if got := u.QueryValues(row.name); !reflect.DeepEqual(got, row.want) {
			t.Errorf("%s: got %q, want %q", row.name, got, row.want)
		}
	}
	values := u.QueryValues("state")
	values[0] = "changed"
	if u.QueryValues("state")[0] != "first" {
		t.Fatal("returned query values alias the URL")
	}
}

func TestQueryValuesConcurrentReadsDoNotInitializeTheSharedURL(t *testing.T) {
	u, err := Parse("https://example.test/?state=first&state=second")
	if err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	for range 32 {
		workers.Go(func() {
			if got := u.QueryValues("state"); !reflect.DeepEqual(got, []string{"first", "second"}) {
				t.Error("concurrent query read changed the values")
			}
		})
	}
	workers.Wait()
}
