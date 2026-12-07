package bilibili

type AnimeCard struct {
	SeasonID    string   `json:"season_id"`
	EpisodeID   string   `json:"episode_id,omitempty"`
	Title       string   `json:"title"`
	SubTitle    string   `json:"sub_title,omitempty"`
	Cover       string   `json:"cover"`
	View        string   `json:"view,omitempty"`
	IndexShow   string   `json:"index_show,omitempty"`
	Styles      []string `json:"styles,omitempty"`
	CardType    string   `json:"card_type,omitempty"`
	Rank        int      `json:"rank,omitempty"`
	PubTimeText string   `json:"pub_time_text,omitempty"`
	PubTimeTS   int64    `json:"pub_time_ts,omitempty"`
	Badge       string   `json:"badge,omitempty"`
	URL         string   `json:"url"`
}

type HomeModule struct {
	ModuleID int64       `json:"module_id"`
	Style    int         `json:"style"`
	Title    string      `json:"title"`
	Cards    []AnimeCard `json:"cards"`
}

type HomePage struct {
	Page    int          `json:"page"`
	HasNext bool         `json:"has_next"`
	Modules []HomeModule `json:"modules"`
}

type TimelineDay struct {
	DayOfWeek     string      `json:"day_of_week"`
	FullDayOfWeek string      `json:"full_day_of_week"`
	DateText      string      `json:"date_text"`
	FullDateText  string      `json:"full_date_text"`
	IsToday       bool        `json:"is_today"`
	Cards         []AnimeCard `json:"cards"`
}

type FilterOption struct {
	Keyword string `json:"keyword"`
	Name    string `json:"name"`
}

type FilterGroup struct {
	Field  string         `json:"field"`
	Name   string         `json:"name"`
	Values []FilterOption `json:"values"`
}

type CatalogOptions struct {
	SeasonType string
	Order      string
	StyleID    string
	AreaID     string
	IndexYear  string
	Page       int
	PageSize   int
}

type CatalogResult struct {
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
	HasMore  bool        `json:"has_more"`
	Cards    []AnimeCard `json:"cards"`
}

type SearchResult struct {
	Keyword  string      `json:"keyword"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
	Items    []AnimeCard `json:"items"`
}

type GenreTag struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

type SeriesItem struct {
	Title    string `json:"title"`
	SeasonID string `json:"season_id"`
	URL      string `json:"url"`
}

type EpisodeItem struct {
	EpisodeID   string `json:"episode_id"`
	ShortTitle  string `json:"short_title"`
	LongTitle   string `json:"long_title"`
	Title       string `json:"title"`
	Cover       string `json:"cover"`
	PublishTime string `json:"publish_time,omitempty"`
	Limit       int    `json:"limit"`
	LimitText   string `json:"limit_text,omitempty"`
	Badge       string `json:"badge,omitempty"`
	URL         string `json:"url"`
}

type EpisodeSection struct {
	Title       string        `json:"title"`
	EpListTitle string        `json:"ep_list_title"`
	Episodes    []EpisodeItem `json:"episodes"`
}

type SeasonDetail struct {
	SeasonID        string           `json:"season_id"`
	Title           string           `json:"title"`
	OriginName      string           `json:"origin_name,omitempty"`
	AliasName       string           `json:"alias_name,omitempty"`
	SeasonType      string           `json:"season_type,omitempty"`
	View            string           `json:"view,omitempty"`
	ReleaseDate     string           `json:"release_date,omitempty"`
	IndexShow       string           `json:"index_show,omitempty"`
	UpdatePattern   string           `json:"update_pattern,omitempty"`
	Description     string           `json:"description,omitempty"`
	Cover           string           `json:"cover,omitempty"`
	HorizontalCover string           `json:"horizontal_cover,omitempty"`
	LimitAreas      []string         `json:"limit_areas,omitempty"`
	Genres          []GenreTag       `json:"genres,omitempty"`
	Series          []SeriesItem     `json:"series,omitempty"`
	Sections        []EpisodeSection `json:"sections,omitempty"`
	TotalEpisodes   int              `json:"total_episodes"`
	URL             string           `json:"url"`
}

type VideoStream struct {
	Quality     int      `json:"quality"`
	Label       string   `json:"label"`
	Width       int      `json:"width"`
	Height      int      `json:"height"`
	Size        int64    `json:"size"`
	Bandwidth   int64    `json:"bandwidth"`
	DurationMS  int64    `json:"duration_ms"`
	Codecs      string   `json:"codecs"`
	MimeType    string   `json:"mime_type"`
	FrameRate   string   `json:"frame_rate,omitempty"`
	AudioQual   int      `json:"audio_quality,omitempty"`
	URL         string   `json:"url"`
	BackupURLs  []string `json:"backup_urls,omitempty"`
	RequiresVIP bool     `json:"requires_vip"`
}

type AudioStream struct {
	Quality    int      `json:"quality"`
	Bandwidth  int64    `json:"bandwidth"`
	Size       int64    `json:"size"`
	DurationMS int64    `json:"duration_ms"`
	Codecs     string   `json:"codecs"`
	MimeType   string   `json:"mime_type"`
	URL        string   `json:"url"`
	BackupURLs []string `json:"backup_urls,omitempty"`
}

type SubtitleItem struct {
	ID      int64  `json:"id"`
	Lang    string `json:"lang"`
	LangKey string `json:"lang_key"`
	URL     string `json:"url"`
}

type PlayInfo struct {
	EpisodeID      string        `json:"episode_id"`
	DefaultQuality int           `json:"default_quality"`
	DurationMS     int64         `json:"duration_ms"`
	ExpireAt       int64         `json:"expire_at"`
	Videos         []VideoStream `json:"videos"`
	Audios         []AudioStream `json:"audios"`
	BestVideo      *VideoStream  `json:"best_video,omitempty"`
	BestAudio      *AudioStream  `json:"best_audio,omitempty"`
	StreamNote     string        `json:"stream_note"`
}

type StreamBundle struct {
	EpisodeID string         `json:"episode_id"`
	Play      *PlayInfo      `json:"play"`
	Subtitles []SubtitleItem `json:"subtitles"`
}
