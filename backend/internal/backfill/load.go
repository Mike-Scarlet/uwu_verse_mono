package backfill

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Problem 是软性问题：不挡灌库，单条降级处理（丢字段、丢一条列表项或丢种类），最后汇总打印。
// 契约层面的违例不走这里，直接 error 整份拒——那是爬虫侧要修的 bug。
type Problem struct {
	Where string // 出问题的记录，形如 "post fantia:123"
	Msg   string
}

// Violations 是整份拒的理由，一次收全：横竖要整份重导，只报第一条要多跑好几轮。
type Violations []error

func (v Violations) Error() string {
	parts := make([]string, len(v))
	for i, e := range v {
		parts[i] = e.Error()
	}
	return strings.Join(parts, "\n")
}

const supportedVersion = 1

// ParseDump 校验并解析一份导出文件。返回的问题列表是降级决定，灌库前由调用方打印；
// error 是 Violations，表示整份不灌：契约违例（版本、枚举、重复键、引用悬空、必填缺失、
// 平台身份自相矛盾），一次报全。
//
// 校验之外还做两件归并，灌库只认归并后的结果（Dump.Circles / Dump.Creators）：
// 圆按名字并成一位媒体创作者，脚本创作者按 (platform, author_id) 认。
func ParseDump(data []byte) (*Dump, []Problem, error) {
	var dump Dump
	if err := json.Unmarshal(data, &dump); err != nil {
		return nil, nil, fmt.Errorf("不是合法的 JSON: %w", err)
	}
	// 版本不对就没法按 v1 的结构往下校验，到此为止
	if dump.Version != supportedVersion {
		return nil, nil, Violations{fmt.Errorf("version 要是 %d，现在是 %d", supportedVersion, dump.Version)}
	}

	var problems []Problem
	var vs Violations

	// 媒体：key 全局唯一，必填齐全，枚举只认两种
	mediaKeys := make(map[string]bool, len(dump.Media))
	for i := range dump.Media {
		m := &dump.Media[i]
		where := "media " + m.Key
		if m.Key == "" {
			vs = append(vs, fmt.Errorf("media[%d] 缺 key", i))
			where = fmt.Sprintf("media[%d]", i)
		} else if mediaKeys[m.Key] {
			vs = append(vs, fmt.Errorf("media key 重复：%s", m.Key))
		}
		mediaKeys[m.Key] = true
		if m.Title == "" {
			vs = append(vs, fmt.Errorf("%s 缺 title", where))
		}
		if m.Circle.Name == "" {
			vs = append(vs, fmt.Errorf("%s 缺 circle.name", where))
		}
		if m.MediaType != "video" && m.MediaType != "audio" {
			vs = append(vs, fmt.Errorf("%s 缺 media_type 或不认识（%q），只认 video / audio", where, m.MediaType))
		}
	}

	// 投稿：引用的媒体必须都在本份文件里，(platform, platform_post_id) 唯一
	seenPosts := make(map[string]bool, len(dump.Posts))
	for i := range dump.Posts {
		p := &dump.Posts[i]
		identified := p.URL != "" && p.Platform != "" && p.PlatformPostID != ""
		if !identified {
			vs = append(vs, fmt.Errorf("posts[%d] 缺 url / platform / platform_post_id", i))
		}
		id := p.Platform + ":" + p.PlatformPostID
		where := "post " + id
		if identified {
			if seenPosts[id] {
				vs = append(vs, fmt.Errorf("post 重复：%s", id))
			}
			seenPosts[id] = true
		}
		if p.ScriptCreator.Platform == "" || p.ScriptCreator.AuthorID == "" || p.ScriptCreator.Name == "" {
			vs = append(vs, fmt.Errorf("%s 的 script_creator 缺 platform / author_id / name", where))
		}
		if p.IsPaid == nil {
			vs = append(vs, fmt.Errorf("%s 缺 is_paid", where))
		}
		if len(p.MediaKeys) == 0 {
			vs = append(vs, fmt.Errorf("%s 的 media_keys 是空的：非脚本帖爬虫侧本来就不导出", where))
		}
		for _, key := range p.MediaKeys {
			if key == "" || !mediaKeys[key] {
				vs = append(vs, fmt.Errorf("%s 引用的媒体 %s 不在本份文件里", where, key))
			}
		}
	}
	if len(vs) > 0 {
		return nil, nil, vs
	}

	// 归并一：圆按名字并成一位媒体创作者（契约的口径）。同名的各条合成一条——平台身份和别名
	// 取并集，主页取先到的非空值，不随文件里的先后丢东西。平台身份有两处库上存不下（一个账号
	// 只属于一位创作者、一位创作者在一个平台上只有一个身份，D33），那是导出侧自相矛盾，
	// 照样整份拒。
	circleAt := make(map[string]int)
	accountOf := make(map[string]string) // "platform:author_id" -> 圆名
	for i := range dump.Media {
		m := &dump.Media[i]
		name := m.Circle.Name
		at, ok := circleAt[name]
		if !ok {
			dump.Circles = append(dump.Circles, Circle{Name: name})
			at = len(dump.Circles) - 1
			circleAt[name] = at
		}
		c := &dump.Circles[at]
		where := "circle " + name
		c.HomepageURL = pickFirst(&problems, where, "homepage_url", c.HomepageURL, m.Circle.HomepageURL)
		c.Aliases = appendUnique(c.Aliases, m.Circle.Aliases...)

		for _, id := range m.Circle.Platforms {
			if id.Platform == "" || id.AuthorID == "" {
				problems = append(problems, Problem{Where: where, Msg: fmt.Sprintf(
					"platforms 里一条缺 platform 或 author_id（%+v），这一条没灌", id)})
				continue
			}
			account := id.Platform + ":" + id.AuthorID
			// 这个圆在同一平台上已经有的那条身份（库上一位创作者一个平台一行）
			j := slices.IndexFunc(c.Platforms, func(p PlatformID) bool { return p.Platform == id.Platform })
			switch owner, taken := accountOf[account]; {
			case taken && owner != name:
				// 这个账号已经是别人的：库上一个账号只属于一位创作者
				vs = append(vs, fmt.Errorf("平台账号 %s 同时挂在圆 %q 和 %q 名下：一个账号只属于一位创作者",
					account, owner, name))
				continue
			case taken:
				// 同一条身份又出现一次：地址不同的话留先到的
				c.Platforms[j].URL = pickFirst(&problems, where, "平台身份 "+account+" 的 url",
					c.Platforms[j].URL, id.URL)
				continue
			case j >= 0:
				vs = append(vs, fmt.Errorf("圆 %q 在平台 %s 上有两个账号：%s 和 %s：一位创作者在一个平台上只有一个身份",
					name, id.Platform, c.Platforms[j].AuthorID, id.AuthorID))
				continue
			}
			accountOf[account] = name
			c.Platforms = append(c.Platforms, id)
		}

		// 下载方式：缺必填项的那一条丢掉记问题，一条坏了不挡整部作品；完全一样的两条按一条算
		var downloads []Download
		for _, d := range m.Downloads {
			if d.Platform == "" || d.URL == "" {
				problems = append(problems, Problem{Where: "media " + m.Key, Msg: fmt.Sprintf(
					"downloads 里一条缺 platform 或 url（%+v），这一条没灌", d)})
				continue
			}
			downloads = appendUnique(downloads, d)
		}
		m.Downloads = downloads
		m.Genres = appendUnique(nil, m.Genres...)
		m.Aliases = appendUnique(nil, m.Aliases...)
	}

	// 归并二：脚本创作者按 (platform, author_id) 认，一条账号一位。同一账号的各帖合成一条：
	// 名字和主页取先到的非空值，别名取并集。
	creatorAt := make(map[creatorKey]int)
	for i := range dump.Posts {
		p := &dump.Posts[i]
		sc := &p.ScriptCreator
		ck := creatorKey{sc.Platform, sc.AuthorID}
		at, ok := creatorAt[ck]
		if !ok {
			dump.Creators = append(dump.Creators, ScriptCreator{Platform: sc.Platform, AuthorID: sc.AuthorID})
			at = len(dump.Creators) - 1
			creatorAt[ck] = at
		}
		c := &dump.Creators[at]
		where := "script_creator " + sc.Platform + ":" + sc.AuthorID
		c.Name = pickFirst(&problems, where, "name", c.Name, sc.Name)
		c.URL = pickFirst(&problems, where, "url", c.URL, sc.URL)
		c.HomepageURL = pickFirst(&problems, where, "homepage_url", c.HomepageURL, sc.HomepageURL)
		c.Aliases = appendUnique(c.Aliases, sc.Aliases...)

		// 列表里的重复项按一条算：media_keys 里同一个作品出现两次，同一个单元下会挂两条一样的 post
		p.MediaKeys = appendUnique(nil, p.MediaKeys...)
		p.Kinds = appendUnique(nil, p.Kinds...)

		if p.PublishedAt != "" {
			if _, err := time.Parse(time.RFC3339, p.PublishedAt); err != nil {
				problems = append(problems, Problem{Where: "post " + p.Platform + ":" + p.PlatformPostID, Msg: fmt.Sprintf(
					"published_at %q 不是 RFC3339，灌成 NULL", p.PublishedAt)})
				p.PublishedAt = ""
			}
		}
	}
	if len(vs) > 0 {
		return nil, nil, vs
	}

	return &dump, problems, nil
}

// pickFirst 是同一记录的同一字段给了多个值时的取法：取先到的非空值，后面不同的值丢掉并记一条问题。
// 结果不随文件里记录的先后变（空值不抢位），丢掉的值有地方看。
func pickFirst(problems *[]Problem, where, field, cur, next string) string {
	if next == "" || next == cur {
		return cur
	}
	if cur == "" {
		return next
	}
	*problems = append(*problems, Problem{Where: where, Msg: fmt.Sprintf(
		"%s 有不同的值：取了 %q，丢了 %q", field, cur, next)})
	return cur
}

// appendUnique 往列表里追加，丢掉零值项，重复的只留第一条：列表字段都是集合，同一条出现两次不多带信息
func appendUnique[T comparable](list []T, more ...T) []T {
	var zero T
	for _, item := range more {
		if item == zero || slices.Contains(list, item) {
			continue
		}
		list = append(list, item)
	}
	return list
}
