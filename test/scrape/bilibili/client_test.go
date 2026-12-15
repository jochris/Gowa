package bilibili_test

import (
	"context"
	"gowa/scrape/bilibili"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseBilibiliURL(t *testing.T) {
	tests := []struct {
		in         string
		wantSeason string
		wantEp     string
	}{
		{"https://www.bilibili.tv/id/play/2069747/12599570", "2069747", "12599570"},
		{"https://www.bilibili.tv/en/play/2069747", "2069747", ""},
		{"2069747", "2069747", ""},
		{"not-a-url", "", ""},
	}
	for _, tc := range tests {
		s, e := bilibili.ParseBilibiliURL(tc.in)
		if s != tc.wantSeason || e != tc.wantEp {
			t.Errorf("ParseBilibiliURL(%q) = (%q, %q), want (%q, %q)", tc.in, s, e, tc.wantSeason, tc.wantEp)
		}
	}
}

func TestClientMockEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/id/anime", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "buvid3", Value: "test-buvid3", Path: "/"})
		_, _ = w.Write([]byte("<html>ok</html>"))
	})
	mux.HandleFunc("/v2/anime/page", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{"has_next":true,"modules":[{"module_id":1,"style":2002,"title":"Sedang Tren","cards":[{"season_id":"2069747","title":"Blue Lock","cover":"https://pic.bstarstatic.com/c.png","view":"100M","index_show":"Tamat"}]}]}}`))
	})
	mux.HandleFunc("/v2/ogv/index/items_v2", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{"cards":[{"season_id":"2456081","title":"LINGCAGE","cover":"https://pic.bstarstatic.com/l.png","index_show":"Segera"}]}}`))
	})
	mux.HandleFunc("/v2/ogv/play/season_info", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{"season":{"season_id":"2069747","title":"Blue Lock","origin_name":"ブルーロック","index_show":"Tamat","description":"Sepak bola","styles":[{"id":20024,"title":"Olahraga"}]}}}`))
	})
	mux.HandleFunc("/v2/ogv/play/series", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{"series":[{"title":"S1","season_id":"2069747"},{"title":"S2","season_id":"2118081"}]}}`))
	})
	mux.HandleFunc("/v2/ogv/play/episodes", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{"sections":[{"title":"","ep_list_title":"1-20","episodes":[{"episode_id":"12599570","short_title_display":"E1","long_title_display":"Impian","title_display":"E1 - Impian","limit":0}]}]}}`))
	})
	mux.HandleFunc("/playurl", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{"playurl":{"quality":16,"duration":1489000,"expire_at":1999999999,"video":[{"video_resource":{"quality":80,"width":1920,"height":1080,"size":2000,"url":"","mime_type":"video/mp4"},"stream_info":{"desc_words":"1080P"}},{"video_resource":{"quality":32,"width":852,"height":480,"size":1000,"url":"https://cdn.example/video480.m4s","backup_url":["https://cdn2.example/video480.m4s"],"mime_type":"video/mp4"},"stream_info":{"desc_words":"480P"}}],"audio_resource":[{"quality":30280,"size":300,"url":"https://cdn.example/audio.m4s","mime_type":"audio/mp4"}]}}}`))
	})
	mux.HandleFunc("/v2/subtitle", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"code":0,"message":"OK","data":{"subtitles":[{"subtitle_id":1,"lang":"Bahasa Indonesia","lang_key":"id","url":"https://s.bstarstatic.com/sub.ass"}]}}`))
	})

	ts := httptest.NewServer(mux)
	defer ts.Close()

	client, err := bilibili.NewClient(bilibili.WithBaseURLs(ts.URL, ts.URL), bilibili.WithHTTPClient(ts.Client()))
	if err != nil {
		t.Fatalf("NewClient failed: %v", err)
	}

	ctx := context.Background()

	home, err := client.GetHome(ctx, 1)
	if err != nil || len(home.Modules) != 1 || home.Modules[0].Cards[0].Title != "Blue Lock" {
		t.Fatalf("GetHome failed: home=%+v, err=%v", home, err)
	}

	newAnime, err := client.GetNewAnime(ctx, 1, 5)
	if err != nil || len(newAnime.Cards) != 1 || newAnime.Cards[0].SeasonID != "2456081" {
		t.Fatalf("GetNewAnime failed: res=%+v, err=%v", newAnime, err)
	}

	detail, err := client.GetSeasonDetail(ctx, "https://www.bilibili.tv/id/play/2069747")
	if err != nil || detail.Title != "Blue Lock" || len(detail.Series) != 2 || detail.TotalEpisodes != 1 {
		t.Fatalf("GetSeasonDetail failed: detail=%+v, err=%v", detail, err)
	}

	bundle, err := client.GetStreamBundle(ctx, "https://www.bilibili.tv/id/play/2069747/12599570")
	if err != nil {
		t.Fatalf("GetStreamBundle failed: %v", err)
	}
	if bundle.Play.BestVideo == nil || bundle.Play.BestVideo.Quality != 32 || bundle.Play.BestVideo.URL != "https://cdn.example/video480.m4s" {
		t.Fatalf("unexpected BestVideo: %+v", bundle.Play.BestVideo)
	}
	if bundle.Play.BestAudio == nil || bundle.Play.BestAudio.URL != "https://cdn.example/audio.m4s" {
		t.Fatalf("unexpected BestAudio: %+v", bundle.Play.BestAudio)
	}
	if len(bundle.Subtitles) != 1 || bundle.Subtitles[0].LangKey != "id" {
		t.Fatalf("unexpected Subtitles: %+v", bundle.Subtitles)
	}
}
