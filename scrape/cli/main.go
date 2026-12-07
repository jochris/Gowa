package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gowa/scrape/bilibili"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	client, err := bilibili.NewClient()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error init client: %v\n", err)
		os.Exit(1)
	}

	sub := strings.ToLower(strings.TrimSpace(os.Args[1]))
	args := os.Args[2:]

	timeout := 45 * time.Second
	if sub == "download" {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var result any

	switch sub {
	case "home":
		page := parseIntArg(args, 0, 1)
		result, err = client.GetHome(ctx, page)

	case "new":
		page := parseIntArg(args, 0, 1)
		pageSize := parseIntArg(args, 1, 20)
		result, err = client.GetNewAnime(ctx, page, pageSize)

	case "trending":
		result, err = client.GetTrending(ctx)

	case "top":
		result, err = client.GetTopHits(ctx)

	case "foryou":
		result, err = client.GetForYou(ctx)

	case "timeline":
		result, err = client.GetTimeline(ctx)

	case "filters":
		result, err = client.GetFilters(ctx)

	case "search":
		if len(args) == 0 {
			fatalf("penggunaan: search <keyword>")
		}
		result, err = client.Search(ctx, strings.Join(args, " "), 1, 20)

	case "detail":
		if len(args) == 0 {
			fatalf("penggunaan: detail <season_id|url>")
		}
		result, err = client.GetSeasonDetail(ctx, args[0])

	case "eps", "episodes":
		if len(args) == 0 {
			fatalf("penggunaan: eps <season_id|url>")
		}
		result, err = client.GetEpisodes(ctx, args[0])

	case "stream", "play":
		if len(args) == 0 {
			fatalf("penggunaan: stream <episode_id|url>")
		}
		result, err = client.GetStreamBundle(ctx, args[0])

	case "download", "dl":
		if len(args) == 0 {
			fatalf("penggunaan: download <episode_id|url> [output.mp4] [quality_id]")
		}
		outPath := ""
		if len(args) >= 2 {
			outPath = args[1]
		}
		quality := parseIntArg(args, 2, 0)
		savedPath, dlErr := client.DownloadMP4(ctx, args[0], quality, outPath)
		if dlErr != nil {
			fatalf("gagal download mp4: %v", dlErr)
		}
		fmt.Printf("Berhasil disimpan ke: %s\n", savedPath)
		return

	default:
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fatalf("gagal menjalankan %q: %v", sub, err)
	}

	out, err := bilibili.PrettyJSON(result)
	if err != nil {
		fatalf("gagal format JSON: %v", err)
	}
	fmt.Println(out)
}

func parseIntArg(args []string, idx, fallback int) int {
	if idx >= len(args) {
		return fallback
	}
	v, err := strconv.Atoi(strings.TrimSpace(args[idx]))
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "Error: "+format+"\n", args...)
	os.Exit(1)
}

func printUsage() {
	fmt.Println(`Bstation (bilibili.tv) Scraper CLI

Penggunaan:
  go run ./scrape/cli <perintah> [argumen]

Perintah:
  home [page]                             Halaman Home Anime (banner, tren, kurasi)
  new [page] [pagesize]                   Daftar anime terbaru (order=Terbaru)
  trending                                Daftar anime sedang trending
  top                                     Daftar anime Top Hits / ranking
  foryou                                  Rekomendasi anime "Untuk Kamu"
  timeline                                Jadwal rilis & update episode per hari
  filters                                 Daftar filter katalog (genre, tahun, daerah)
  search <keyword>                        Cari judul anime
  detail <season_id|url>                  Detail anime + series terkait + daftar episode
  eps <season_id|url>                     Daftar seluruh episode suatu season
  stream <episode_id|url>                 Direct stream URL video/audio (.m4s) & subtitle (.ass)
  download <episode_id|url> [out] [qual]  Remux lossless direct stream ke file .mp4 tunggal`)
}
