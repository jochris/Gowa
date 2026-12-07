package bilibili

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/tidwall/gjson"
)

const (
	defaultWebBase = "https://www.bilibili.tv"
	defaultAPIBase = "https://api.bilibili.tv/intl/gateway/web"
	defaultLocale  = "id_ID"
	defaultLang    = "id"
	defaultUA      = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var (
	rePlayURL = regexp.MustCompile(`(?i)bilibili\.tv/[a-z-]+/play/(\d+)(?:/(\d+))?`)
	reDigits  = regexp.MustCompile(`^\d+$`)
)

type Client struct {
	httpClient *http.Client
	webBase    string
	apiBase    string
	locale     string
	lang       string
	rawCookie  string

	sessionMu   sync.Mutex
	sessionInit bool
}

type Option func(*Client)

func WithLocale(locale string) Option {
	return func(c *Client) {
		if strings.TrimSpace(locale) != "" {
			c.locale = strings.TrimSpace(locale)
			parts := strings.SplitN(c.locale, "_", 2)
			if len(parts) > 0 && parts[0] != "" {
				c.lang = strings.ToLower(parts[0])
			}
		}
	}
}

func WithCookie(cookie string) Option {
	return func(c *Client) {
		c.rawCookie = strings.TrimSpace(cookie)
	}
}

func WithBaseURLs(webBase, apiBase string) Option {
	return func(c *Client) {
		if webBase != "" {
			c.webBase = strings.TrimRight(webBase, "/")
		}
		if apiBase != "" {
			c.apiBase = strings.TrimRight(apiBase, "/")
		}
	}
}

func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) {
		if hc != nil {
			c.httpClient = hc
		}
	}
}

func NewClient(opts ...Option) (*Client, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("gagal membuat cookie jar: %w", err)
	}

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	c := &Client{
		httpClient: &http.Client{
			Jar:       jar,
			Transport: transport,
			Timeout:   30 * time.Second,
		},
		webBase:   defaultWebBase,
		apiBase:   defaultAPIBase,
		locale:    defaultLocale,
		lang:      defaultLang,
		rawCookie: strings.TrimSpace(os.Getenv("BILIBILI_COOKIE")),
	}

	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}

	return c, nil
}

func (c *Client) EnsureSession(ctx context.Context) error {
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()

	if c.sessionInit || c.rawCookie != "" {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/%s/anime", c.webBase, c.lang), nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "id-ID,id;q=0.9,en-US;q=0.8,en;q=0.7")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("gagal inisialisasi sesi Bstation: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	c.sessionInit = true
	return nil
}

func (c *Client) getJSON(ctx context.Context, path string, params url.Values, referer string, needSession bool) (gjson.Result, error) {
	if needSession {
		if err := c.EnsureSession(ctx); err != nil {
			return gjson.Result{}, err
		}
	}

	q := url.Values{}
	q.Set("s_locale", c.locale)
	q.Set("platform", "web")
	for k, vals := range params {
		for _, v := range vals {
			q.Set(k, v)
		}
	}

	endpoint := fmt.Sprintf("%s/%s?%s", c.apiBase, strings.TrimPrefix(path, "/"), q.Encode())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return gjson.Result{}, fmt.Errorf("gagal membuat request %s: %w", path, err)
	}

	if referer == "" {
		referer = fmt.Sprintf("%s/%s/anime", c.webBase, c.lang)
	}
	req.Header.Set("User-Agent", defaultUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Origin", c.webBase)
	req.Header.Set("Referer", referer)
	if c.rawCookie != "" {
		req.Header.Set("Cookie", c.rawCookie)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return gjson.Result{}, fmt.Errorf("request %s gagal: %w", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 10*1024*1024))
	if err != nil {
		return gjson.Result{}, fmt.Errorf("gagal membaca respon %s: %w", path, err)
	}
	if resp.StatusCode != http.StatusOK {
		return gjson.Result{}, fmt.Errorf("endpoint %s mengembalikan HTTP %d", path, resp.StatusCode)
	}

	res := gjson.ParseBytes(body)
	code := res.Get("code").Int()
	if code != 0 {
		return gjson.Result{}, fmt.Errorf("API %s error (code=%d): %s", path, code, res.Get("message").String())
	}

	return res.Get("data"), nil
}

func ParseBilibiliURL(input string) (seasonID, episodeID string) {
	trimmed := strings.TrimSpace(input)
	if m := rePlayURL.FindStringSubmatch(trimmed); len(m) >= 2 {
		seasonID = m[1]
		if len(m) >= 3 {
			episodeID = m[2]
		}
		return seasonID, episodeID
	}
	if reDigits.MatchString(trimmed) {
		return trimmed, ""
	}
	return "", ""
}

func (c *Client) buildPlayURL(seasonID, episodeID string) string {
	if seasonID == "" {
		return ""
	}
	if episodeID != "" {
		return fmt.Sprintf("%s/%s/play/%s/%s", c.webBase, c.lang, seasonID, episodeID)
	}
	return fmt.Sprintf("%s/%s/play/%s", c.webBase, c.lang, seasonID)
}

func (c *Client) parseCard(item gjson.Result) AnimeCard {
	seasonID := item.Get("season_id").String()
	episodeID := item.Get("episode_id").String()

	var styles []string
	for _, s := range item.Get("style_list").Array() {
		if v := strings.TrimSpace(s.String()); v != "" {
			styles = append(styles, v)
		}
	}
	if len(styles) == 0 {
		for _, s := range item.Get("styles").Array() {
			if v := strings.TrimSpace(s.Get("title").String()); v != "" {
				styles = append(styles, v)
			}
		}
	}

	cover := item.Get("cover").String()
	if cover == "" {
		cover = item.Get("horizontal_cover").String()
	}

	return AnimeCard{
		SeasonID:    seasonID,
		EpisodeID:   episodeID,
		Title:       strings.TrimSpace(item.Get("title").String()),
		SubTitle:    strings.TrimSpace(item.Get("sub_title").String()),
		Cover:       cover,
		View:        strings.TrimSpace(item.Get("view").String()),
		IndexShow:   strings.TrimSpace(item.Get("index_show").String()),
		Styles:      styles,
		CardType:    item.Get("card_type").String(),
		Rank:        int(item.Get("rank_info.rank").Int()),
		PubTimeText: item.Get("pub_time_text").String(),
		PubTimeTS:   item.Get("pub_time_ts").Int(),
		Badge:       strings.TrimSpace(item.Get("corner_mark.text").String()),
		URL:         c.buildPlayURL(seasonID, episodeID),
	}
}

func generateRequestID() string {
	now := time.Now().UnixMilli()
	part := func() string {
		n := rand.Int63n(900) + 100
		return strconv.FormatInt(n, 36) + strconv.FormatInt(now, 36)
	}
	return part() + "-" + part()
}

func (c *Client) GetHome(ctx context.Context, page int) (*HomePage, error) {
	if page <= 0 {
		page = 1
	}
	params := url.Values{}
	params.Set("page_type", "4")
	params.Set("pn", strconv.Itoa(page))
	params.Set("request_id", generateRequestID())

	data, err := c.getJSON(ctx, "v2/anime/page", params, "", true)
	if err != nil {
		return nil, err
	}

	out := &HomePage{
		Page:    page,
		HasNext: data.Get("has_next").Bool(),
	}

	for _, mod := range data.Get("modules").Array() {
		m := HomeModule{
			ModuleID: mod.Get("module_id").Int(),
			Style:    int(mod.Get("style").Int()),
			Title:    strings.TrimSpace(mod.Get("title").String()),
		}
		if m.Title == "" && m.Style == 2001 {
			m.Title = "Banner Unggulan"
		}
		for _, card := range mod.Get("cards").Array() {
			parsed := c.parseCard(card)
			if parsed.SeasonID != "" || parsed.Title != "" {
				m.Cards = append(m.Cards, parsed)
			}
		}
		if len(m.Cards) > 0 {
			out.Modules = append(out.Modules, m)
		}
	}

	return out, nil
}

func (c *Client) GetTrending(ctx context.Context) ([]AnimeCard, error) {
	data, err := c.getJSON(ctx, "v2/home/ogv/trending", nil, "", false)
	if err != nil {
		return nil, err
	}

	var cards []AnimeCard
	for _, item := range data.Get("cards").Array() {
		cards = append(cards, c.parseCard(item))
	}
	return cards, nil
}

func (c *Client) GetTopHits(ctx context.Context) ([]AnimeCard, error) {
	data, err := c.getJSON(ctx, "v2/anime/top_hits", nil, "", false)
	if err != nil {
		return nil, err
	}

	var cards []AnimeCard
	for _, item := range data.Get("cards").Array() {
		cards = append(cards, c.parseCard(item))
	}
	return cards, nil
}

func (c *Client) GetForYou(ctx context.Context) ([]AnimeCard, error) {
	data, err := c.getJSON(ctx, "v2/anime/for_you", nil, "", true)
	if err != nil {
		return nil, err
	}

	var cards []AnimeCard
	for _, item := range data.Get("cards").Array() {
		cards = append(cards, c.parseCard(item))
	}
	return cards, nil
}

func (c *Client) GetFilters(ctx context.Context) ([]FilterGroup, error) {
	data, err := c.getJSON(ctx, "v2/anime/filters", nil, "", false)
	if err != nil {
		return nil, err
	}

	var groups []FilterGroup
	items := data.Get("items")
	for _, field := range data.Get("fields").Array() {
		key := field.String()
		gNode := items.Get(key)
		if !gNode.Exists() {
			continue
		}
		fg := FilterGroup{
			Field: gNode.Get("field").String(),
			Name:  gNode.Get("name").String(),
		}
		for _, v := range gNode.Get("values").Array() {
			fg.Values = append(fg.Values, FilterOption{
				Keyword: v.Get("keyword").String(),
				Name:    strings.TrimSpace(v.Get("name").String()),
			})
		}
		groups = append(groups, fg)
	}
	return groups, nil
}

func (c *Client) GetCatalog(ctx context.Context, opts CatalogOptions) (*CatalogResult, error) {
	if opts.SeasonType == "" {
		opts.SeasonType = "1,4"
	}
	if opts.Order == "" {
		opts.Order = "2"
	}
	if opts.Page <= 0 {
		opts.Page = 1
	}
	if opts.PageSize <= 0 {
		opts.PageSize = 20
	}

	params := url.Values{}
	params.Set("season_type", opts.SeasonType)
	params.Set("order", opts.Order)
	params.Set("page", strconv.Itoa(opts.Page))
	params.Set("pagesize", strconv.Itoa(opts.PageSize))
	if opts.StyleID != "" {
		params.Set("style_id", opts.StyleID)
	}
	if opts.AreaID != "" {
		params.Set("area_id", opts.AreaID)
	}
	if opts.IndexYear != "" {
		params.Set("index_year", opts.IndexYear)
	}

	data, err := c.getJSON(ctx, "v2/ogv/index/items_v2", params, "", true)
	if err != nil {
		return nil, err
	}

	var cards []AnimeCard
	for _, item := range data.Get("cards").Array() {
		cards = append(cards, c.parseCard(item))
	}

	return &CatalogResult{
		Page:     opts.Page,
		PageSize: opts.PageSize,
		HasMore:  len(cards) >= opts.PageSize,
		Cards:    cards,
	}, nil
}

func (c *Client) GetNewAnime(ctx context.Context, page, pageSize int) (*CatalogResult, error) {
	return c.GetCatalog(ctx, CatalogOptions{
		SeasonType: "1,4",
		Order:      "2",
		Page:       page,
		PageSize:   pageSize,
	})
}

func (c *Client) GetTimeline(ctx context.Context) ([]TimelineDay, error) {
	data, err := c.getJSON(ctx, "v2/ogv/timeline", nil, "", false)
	if err != nil {
		return nil, err
	}

	var days []TimelineDay
	for _, item := range data.Get("items").Array() {
		day := TimelineDay{
			DayOfWeek:     item.Get("day_of_week").String(),
			FullDayOfWeek: item.Get("full_day_of_week").String(),
			DateText:      item.Get("date_text").String(),
			FullDateText:  item.Get("full_date_text").String(),
			IsToday:       item.Get("is_today").Bool(),
		}
		for _, card := range item.Get("cards").Array() {
			day.Cards = append(day.Cards, c.parseCard(card))
		}
		days = append(days, day)
	}
	return days, nil
}

func (c *Client) Search(ctx context.Context, keyword string, page, pageSize int) (*SearchResult, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("kata kunci pencarian kosong")
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	params := url.Values{}
	params.Set("keyword", keyword)
	params.Set("pn", strconv.Itoa(page))
	params.Set("ps", strconv.Itoa(pageSize))

	data, err := c.getJSON(ctx, "v2/search_v2/anime", params, fmt.Sprintf("%s/%s/search-result?q=%s", c.webBase, c.lang, url.QueryEscape(keyword)), false)
	if err != nil {
		return nil, err
	}

	var items []AnimeCard
	for _, it := range data.Get("items").Array() {
		items = append(items, c.parseCard(it))
	}

	return &SearchResult{
		Keyword:  keyword,
		Page:     page,
		PageSize: pageSize,
		Items:    items,
	}, nil
}

func (c *Client) GetEpisodes(ctx context.Context, seasonID string) ([]EpisodeSection, error) {
	if s, _ := ParseBilibiliURL(seasonID); s != "" {
		seasonID = s
	}
	if seasonID == "" {
		return nil, fmt.Errorf("season_id tidak valid")
	}

	params := url.Values{}
	params.Set("season_id", seasonID)
	referer := c.buildPlayURL(seasonID, "")

	data, err := c.getJSON(ctx, "v2/ogv/play/episodes", params, referer, false)
	if err != nil {
		return nil, err
	}

	var sections []EpisodeSection
	for _, sec := range data.Get("sections").Array() {
		es := EpisodeSection{
			Title:       strings.TrimSpace(sec.Get("title").String()),
			EpListTitle: strings.TrimSpace(sec.Get("ep_list_title").String()),
		}
		for _, ep := range sec.Get("episodes").Array() {
			epID := ep.Get("episode_id").String()
			es.Episodes = append(es.Episodes, EpisodeItem{
				EpisodeID:   epID,
				ShortTitle:  strings.TrimSpace(ep.Get("short_title_display").String()),
				LongTitle:   strings.TrimSpace(ep.Get("long_title_display").String()),
				Title:       strings.TrimSpace(ep.Get("title_display").String()),
				Cover:       ep.Get("cover").String(),
				PublishTime: ep.Get("publish_time").String(),
				Limit:       int(ep.Get("limit").Int()),
				LimitText:   strings.TrimSpace(ep.Get("limit_text").String()),
				Badge:       strings.TrimSpace(ep.Get("corner_mark.text").String()),
				URL:         c.buildPlayURL(seasonID, epID),
			})
		}
		sections = append(sections, es)
	}
	return sections, nil
}

func (c *Client) GetSeasonDetail(ctx context.Context, seasonID string) (*SeasonDetail, error) {
	if s, _ := ParseBilibiliURL(seasonID); s != "" {
		seasonID = s
	}
	if seasonID == "" {
		return nil, fmt.Errorf("season_id tidak valid")
	}

	params := url.Values{}
	params.Set("season_id", seasonID)
	referer := c.buildPlayURL(seasonID, "")

	var (
		wg          sync.WaitGroup
		seasonData  gjson.Result
		seasonErr   error
		seriesData  gjson.Result
		sections    []EpisodeSection
		episodesErr error
	)

	wg.Add(3)
	go func() {
		defer wg.Done()
		seasonData, seasonErr = c.getJSON(ctx, "v2/ogv/play/season_info", params, referer, false)
	}()
	go func() {
		defer wg.Done()
		seriesData, _ = c.getJSON(ctx, "v2/ogv/play/series", params, referer, false)
	}()
	go func() {
		defer wg.Done()
		sections, episodesErr = c.GetEpisodes(ctx, seasonID)
	}()
	wg.Wait()

	if seasonErr != nil {
		return nil, seasonErr
	}

	s := seasonData.Get("season")
	detail := &SeasonDetail{
		SeasonID:        s.Get("season_id").String(),
		Title:           strings.TrimSpace(s.Get("title").String()),
		OriginName:      strings.TrimSpace(s.Get("origin_name").String()),
		AliasName:       strings.TrimSpace(s.Get("alias_name").String()),
		SeasonType:      strings.TrimSpace(s.Get("season_type").String()),
		View:            strings.TrimSpace(s.Get("view").String()),
		ReleaseDate:     strings.TrimSpace(s.Get("player_date").String()),
		IndexShow:       strings.TrimSpace(s.Get("index_show").String()),
		UpdatePattern:   strings.TrimSpace(s.Get("update_pattern").String()),
		Description:     strings.TrimSpace(s.Get("description").String()),
		Cover:           s.Get("cover").String(),
		HorizontalCover: s.Get("horizontal_cover").String(),
		URL:             c.buildPlayURL(seasonID, ""),
	}

	for _, area := range s.Get("limit_areas").Array() {
		if a := strings.TrimSpace(area.String()); a != "" {
			detail.LimitAreas = append(detail.LimitAreas, a)
		}
	}
	for _, g := range s.Get("styles").Array() {
		detail.Genres = append(detail.Genres, GenreTag{
			ID:    g.Get("id").Int(),
			Title: strings.TrimSpace(g.Get("title").String()),
		})
	}
	for _, sr := range seriesData.Get("series").Array() {
		srID := sr.Get("season_id").String()
		detail.Series = append(detail.Series, SeriesItem{
			Title:    strings.TrimSpace(sr.Get("title").String()),
			SeasonID: srID,
			URL:      c.buildPlayURL(srID, ""),
		})
	}
	if episodesErr == nil {
		detail.Sections = sections
		for _, sec := range sections {
			detail.TotalEpisodes += len(sec.Episodes)
		}
	}

	return detail, nil
}

func (c *Client) GetPlayURL(ctx context.Context, episodeID string) (*PlayInfo, error) {
	if _, ep := ParseBilibiliURL(episodeID); ep != "" {
		episodeID = ep
	} else if s, _ := ParseBilibiliURL(episodeID); s != "" && reDigits.MatchString(episodeID) {
		episodeID = s
	}
	episodeID = strings.TrimSpace(episodeID)
	if !reDigits.MatchString(episodeID) {
		return nil, fmt.Errorf("episode_id tidak valid: %q", episodeID)
	}

	params := url.Values{}
	params.Set("ep_id", episodeID)
	referer := fmt.Sprintf("%s/%s/anime", c.webBase, c.lang)

	data, err := c.getJSON(ctx, "playurl", params, referer, false)
	if err != nil {
		return nil, err
	}

	pu := data.Get("playurl")
	info := &PlayInfo{
		EpisodeID:      episodeID,
		DefaultQuality: int(pu.Get("quality").Int()),
		DurationMS:     pu.Get("duration").Int(),
		ExpireAt:       pu.Get("expire_at").Int(),
		StreamNote:     "Bstation menyajikan stream DASH terpisah: video (video/mp4 .m4s) dan audio (audio/mp4 .m4s). Gunakan DownloadMP4() untuk remux lossless ke file .mp4 tunggal.",
	}

	for _, v := range pu.Get("video").Array() {
		vr := v.Get("video_resource")
		si := v.Get("stream_info")

		var backups []string
		for _, bu := range vr.Get("backup_url").Array() {
			if u := strings.TrimSpace(bu.String()); u != "" {
				backups = append(backups, u)
			}
		}

		streamURL := strings.TrimSpace(vr.Get("url").String())
		if streamURL == "" && len(backups) > 0 {
			streamURL = backups[0]
		}

		vs := VideoStream{
			Quality:     int(vr.Get("quality").Int()),
			Label:       strings.TrimSpace(si.Get("desc_words").String()),
			Width:       int(vr.Get("width").Int()),
			Height:      int(vr.Get("height").Int()),
			Size:        vr.Get("size").Int(),
			Bandwidth:   vr.Get("bandwidth").Int(),
			DurationMS:  vr.Get("duration").Int(),
			Codecs:      vr.Get("codecs").String(),
			MimeType:    vr.Get("mime_type").String(),
			FrameRate:   vr.Get("frame_rate").String(),
			AudioQual:   int(v.Get("audio_quality").Int()),
			URL:         streamURL,
			BackupURLs:  backups,
			RequiresVIP: streamURL == "",
		}
		info.Videos = append(info.Videos, vs)
	}

	for _, a := range pu.Get("audio_resource").Array() {
		var backups []string
		for _, bu := range a.Get("backup_url").Array() {
			if u := strings.TrimSpace(bu.String()); u != "" {
				backups = append(backups, u)
			}
		}
		streamURL := strings.TrimSpace(a.Get("url").String())
		if streamURL == "" && len(backups) > 0 {
			streamURL = backups[0]
		}

		as := AudioStream{
			Quality:    int(a.Get("quality").Int()),
			Bandwidth:  a.Get("bandwidth").Int(),
			Size:       a.Get("size").Int(),
			DurationMS: a.Get("duration").Int(),
			Codecs:     a.Get("codecs").String(),
			MimeType:   a.Get("mime_type").String(),
			URL:        streamURL,
			BackupURLs: backups,
		}
		info.Audios = append(info.Audios, as)
	}

	sort.SliceStable(info.Videos, func(i, j int) bool {
		if info.Videos[i].Quality != info.Videos[j].Quality {
			return info.Videos[i].Quality > info.Videos[j].Quality
		}
		iAVC := strings.HasPrefix(strings.ToLower(info.Videos[i].Codecs), "avc")
		jAVC := strings.HasPrefix(strings.ToLower(info.Videos[j].Codecs), "avc")
		if iAVC != jAVC {
			return iAVC
		}
		return info.Videos[i].Bandwidth > info.Videos[j].Bandwidth
	})
	sort.SliceStable(info.Audios, func(i, j int) bool {
		return info.Audios[i].Quality > info.Audios[j].Quality
	})

	for i := range info.Videos {
		if info.Videos[i].URL != "" {
			best := info.Videos[i]
			info.BestVideo = &best
			break
		}
	}
	for i := range info.Audios {
		if info.Audios[i].URL != "" {
			best := info.Audios[i]
			info.BestAudio = &best
			break
		}
	}

	return info, nil
}

func (c *Client) GetSubtitles(ctx context.Context, episodeID string) ([]SubtitleItem, error) {
	if _, ep := ParseBilibiliURL(episodeID); ep != "" {
		episodeID = ep
	}
	episodeID = strings.TrimSpace(episodeID)
	if !reDigits.MatchString(episodeID) {
		return nil, fmt.Errorf("episode_id tidak valid: %q", episodeID)
	}

	params := url.Values{}
	params.Set("episode_id", episodeID)

	data, err := c.getJSON(ctx, "v2/subtitle", params, "", false)
	if err != nil {
		return nil, err
	}

	var subs []SubtitleItem
	for _, s := range data.Get("subtitles").Array() {
		subs = append(subs, SubtitleItem{
			ID:      s.Get("subtitle_id").Int(),
			Lang:    strings.TrimSpace(s.Get("lang").String()),
			LangKey: strings.TrimSpace(s.Get("lang_key").String()),
			URL:     strings.TrimSpace(s.Get("url").String()),
		})
	}
	return subs, nil
}

func (c *Client) GetStreamBundle(ctx context.Context, episodeID string) (*StreamBundle, error) {
	if _, ep := ParseBilibiliURL(episodeID); ep != "" {
		episodeID = ep
	}
	episodeID = strings.TrimSpace(episodeID)
	if !reDigits.MatchString(episodeID) {
		return nil, fmt.Errorf("episode_id tidak valid: %q", episodeID)
	}

	var (
		wg      sync.WaitGroup
		play    *PlayInfo
		playErr error
		subs    []SubtitleItem
	)

	wg.Add(2)
	go func() {
		defer wg.Done()
		play, playErr = c.GetPlayURL(ctx, episodeID)
	}()
	go func() {
		defer wg.Done()
		subs, _ = c.GetSubtitles(ctx, episodeID)
	}()
	wg.Wait()

	if playErr != nil {
		return nil, playErr
	}

	return &StreamBundle{
		EpisodeID: episodeID,
		Play:      play,
		Subtitles: subs,
	}, nil
}

func (c *Client) DownloadMP4(ctx context.Context, episodeID string, preferredQuality int, outPath string) (string, error) {
	play, err := c.GetPlayURL(ctx, episodeID)
	if err != nil {
		return "", err
	}

	var chosenVideo *VideoStream
	if preferredQuality > 0 {
		for i := range play.Videos {
			if play.Videos[i].Quality == preferredQuality && play.Videos[i].URL != "" {
				v := play.Videos[i]
				chosenVideo = &v
				break
			}
		}
	}
	if chosenVideo == nil {
		chosenVideo = play.BestVideo
	}
	if chosenVideo == nil || chosenVideo.URL == "" {
		return "", fmt.Errorf("tidak ada stream video publik yang tersedia untuk episode %s (kemungkinan khusus VIP/regional)", play.EpisodeID)
	}

	if outPath == "" {
		outPath = fmt.Sprintf("bstation_%s_%dp.mp4", play.EpisodeID, chosenVideo.Height)
	}
	if dir := filepath.Dir(outPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", fmt.Errorf("gagal membuat direktori output: %w", err)
		}
	}

	headers := fmt.Sprintf("User-Agent: %s\r\nReferer: %s/\r\n", defaultUA, c.webBase)
	args := []string{"-y", "-headers", headers, "-i", chosenVideo.URL}
	if play.BestAudio != nil && play.BestAudio.URL != "" {
		args = append(args, "-headers", headers, "-i", play.BestAudio.URL)
	}
	args = append(args, "-c", "copy", "-movflags", "+faststart", outPath)

	cmd := exec.CommandContext(ctx, "ffmpeg", args...)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("ffmpeg remux mp4 gagal: %w (%s)", err, strings.TrimSpace(string(out)))
	}

	return outPath, nil
}

func PrettyJSON(v any) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}
