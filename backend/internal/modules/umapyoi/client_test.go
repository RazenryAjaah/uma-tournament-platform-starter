package umapyoi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientFiltersUmamusumeAndCaches(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[
			{"id":101,"game_id":1006,"name_en":"Oguri Cap","name_jp":"オグリキャップ","preferred_url":"oguri-cap","category_label_en":"Umamusume","thumb_img":"https://example.test/oguri.png","color_main":"#4C73C9"},
			{"id":102,"game_id":9001,"name_en":"Tazuna Hayakawa","name_jp":"駿川たづな","preferred_url":"tazuna","category_label_en":"Related parties"}
		]`))
	}))
	defer srv.Close()

	client := NewClient(srv.URL)
	chars, src := client.ListCharacters(context.Background(), "")
	if src != "umapyoi.net" {
		t.Fatalf("expected source umapyoi.net, got %s", src)
	}
	if len(chars) != 1 || chars[0].NameEN != "Oguri Cap" {
		t.Fatalf("expected only Umamusume character Oguri Cap, got %+v", chars)
	}

	// Second call must hit in-memory cache.
	filtered, _ := client.ListCharacters(context.Background(), "oguri")
	if len(filtered) != 1 || hits != 1 {
		t.Fatalf("expected cached search hit (hits=%d, len=%d)", hits, len(filtered))
	}
}
