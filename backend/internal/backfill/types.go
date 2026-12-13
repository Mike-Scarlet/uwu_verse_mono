// Package backfill 实现爬虫回灌实验的灌库半边（docs/backfill.md）：读爬虫侧导出的 JSON，
// 整库替换式灌进实验库。这是实验通道，不是正式的写侧接口——D49 的 submit 以后走 OpenAPI
// 契约，到那时这个包退役。数据库的另一半（建实验库）在 scripts/dev-db-crawler.sh。
package backfill

// Dump 爬虫侧导出文件的顶层结构。版本不对齐直接拒绝，爬虫加新字段不影响：未知字段忽略。
type Dump struct {
	Version int     `json:"version"`
	Media   []Media `json:"media"`
	Posts   []Post  `json:"posts"`

	// 归并的结果，不从 JSON 读，由 ParseDump 填：圆按名字并、脚本创作者按 (platform, author_id) 并。
	// 灌库只认这两张，各条 media / post 里的同名字段是归并的原料。
	Circles  []Circle        `json:"-"`
	Creators []ScriptCreator `json:"-"`
}

// Media 一部作品，对应爬虫侧一条 MediaItem（key 就是它的 media_key）。
type Media struct {
	Key          string     `json:"key"`           // 形如 "dlsite:RJ01680022"，post 靠它挂接
	Title        string     `json:"title"`         // 商店注册原名（D53）
	MediaType    string     `json:"media_type"`    // video / audio，必填：不设缺省值，缺省成 video 多半是错的
	ThumbnailKey string     `json:"thumbnail_key"` // 图床成品 key；商店没封面就空
	Circle       Circle     `json:"circle"`        // 圆名 = 媒体创作者
	Aliases      []string   `json:"aliases"`       // 别名表，source 记 crawler
	Genres       []string   `json:"genres"`        // → tag，原文入 tag.name
	Downloads    []Download `json:"downloads"`     // → media_download
}

// Circle 媒体创作者。同名圆并成一位，各条作品上的字段由 ParseDump 合到同一位上。
type Circle struct {
	Name        string       `json:"name"`
	HomepageURL string       `json:"homepage_url"`
	Aliases     []string     `json:"aliases"`
	Platforms   []PlatformID `json:"platforms"` // 平台身份（D33），可缺
}

// PlatformID 一条平台身份。
type PlatformID struct {
	Platform string `json:"platform"`
	AuthorID string `json:"author_id"`
	URL      string `json:"url"` // 该平台的主页，可缺
}

// Download 下载方式。
type Download struct {
	Platform     string `json:"platform"`
	URL          string `json:"url"`
	AffiliateURL string `json:"affiliate_url"` // 可缺：推广地址站长回填（D57），爬虫不造
}

// Post 一条投稿，对应爬虫侧一条 FantiaPostItem。帖子标题不进库——post 表没有标题列。
// media_keys 里的每个 (脚本创作者 × 媒体) 组合生成一个 script_unit，post 在各单元下各挂一条
// （合集帖的存法）。
type Post struct {
	URL            string        `json:"url"`
	Platform       string        `json:"platform"`
	PlatformPostID string        `json:"platform_post_id"` // 平台上的 post id，去重键（D32）
	PublishedAt    string        `json:"published_at"`     // RFC3339；解析不了降级成 NULL 并记一条问题
	IsPaid         *bool         `json:"is_paid"`          // 必填。指针是为了分得清「没给」和 false：没给整份拒
	Kinds          []string      `json:"kinds"`            // 脚本种类短码（D56）；清单外的码降级丢弃并记问题
	ScriptCreator  ScriptCreator `json:"script_creator"`
	MediaKeys      []string      `json:"media_keys"`
}

// ScriptCreator 脚本创作者，同账号按 (platform, author_id) 认。同一账号的各帖由 ParseDump 并成一位。
type ScriptCreator struct {
	Platform    string   `json:"platform"`  // Fantia 就是 "fantia"
	AuthorID    string   `json:"author_id"` // Fantia 的 fanclub id
	URL         string   `json:"url"`       // 该平台主页，可缺
	Name        string   `json:"name"`
	HomepageURL string   `json:"homepage_url"` // 展示用主页，可缺
	Aliases     []string `json:"aliases"`
}

// creatorKey 脚本创作者的身份。
type creatorKey struct {
	platform string
	authorID string
}
