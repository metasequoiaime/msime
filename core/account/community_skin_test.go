package account

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"msime/core/prefs"
)

func TestCommunitySkinPublicListAndDownload(t *testing.T) {
	id := uuid.MustParse("10000000-0000-4000-8000-000000000001")
	design, err := json.Marshal(prefs.DefaultTouchKeyboardSkinDesign())
	if err != nil {
		t.Fatal(err)
	}
	response := `{"id":"` + id.String() + `","name":"合成皮肤","description":"仅用于协议测试","author":"Fixture","design":` + string(design) + `,"downloads":2,"rating_count":1,"rating_average":4,"owned":false,"my_rating":0,"category":"nature"}`
	session, store := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			if r.URL.RequestURI() != communitySkinPath+"?offset=0&q=&include=category" || r.Header.Get("Authorization") != "" {
				t.Errorf("unexpected public request: %s %s", r.Method, r.URL.RequestURI())
			}
			_, _ = io.WriteString(w, `{"skins":[`+response+`],"has_more":false}`)
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == communitySkinPath+"/"+id.String()+"/download" {
			if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
				t.Errorf("download was not authenticated")
			}
			_, _ = io.WriteString(w, `{"design":`+string(design)+`}`)
			return
		}
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.RequestURI())
		w.WriteHeader(http.StatusBadRequest)
	})
	page, err := session.CommunitySkins(context.Background(), 0, "", false, nil, false)
	if err != nil || len(page.Skins) != 1 || page.Skins[0].ID != id.String() {
		t.Fatalf("list: %+v, %v", page, err)
	}
	seedSession(t, store, false, true)
	got, err := session.DownloadCommunitySkin(context.Background(), id, false)
	if err != nil || got != prefs.DefaultTouchKeyboardSkinDesign() {
		t.Fatalf("download: %+v, %v", got, err)
	}
}
