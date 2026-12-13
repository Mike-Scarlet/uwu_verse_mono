package backfill

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Stats 灌完的计数，命令行汇总打印用。
type Stats struct {
	MediaCreators  int
	Media          int
	ScriptCreators int
	ScriptUnits    int
	Posts          int
	Tags           int
	Aliases        int
	PlatformIDs    int
	Downloads      int
}

// Ingest 整库替换式灌入：先清空所有数据表（script_kind 清单是基础数据，不动），再在一个事务里
// 灌完，失败整体回滚，实验库要么是上一份要么是这一份。返回的问题是到这一步才知道的降级决定
// （清单外的脚本种类码、归一后撞车的别名），由调用方接着 ParseDump 的一起打印。
// 只收 ParseDump 校验并归并过的 Dump。正式的写侧接口（D49 submit）落地后整个包退役。
func Ingest(ctx context.Context, pool *pgxpool.Pool, dump *Dump) (Stats, []Problem, error) {
	var stats Stats
	var problems []Problem

	// 脚本种类清单归站点（迁移里那份），dump 只是引用；清单外的码丢掉记问题
	knownKinds := make(map[string]bool)
	rows, err := pool.Query(ctx, `SELECT code FROM script_kind`)
	if err != nil {
		return stats, nil, fmt.Errorf("读脚本种类清单失败（实验库建了吗？scripts/dev-db-crawler.sh）: %w", err)
	}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			rows.Close()
			return stats, nil, fmt.Errorf("读脚本种类清单失败: %w", err)
		}
		knownKinds[code] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return stats, nil, fmt.Errorf("读脚本种类清单失败: %w", err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return stats, nil, fmt.Errorf("开事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// 清掉上一份。RESTART IDENTITY 让 id 从 1 重排，页面上和 SQL 里都好认
	_, err = tx.Exec(ctx, `TRUNCATE media_creator, media_creator_alias, media_creator_platform,
		media, media_alias, media_tag, tag, tag_alias, media_download,
		script_creator, script_creator_alias, script_creator_platform,
		script_unit, script_unit_kind, post RESTART IDENTITY CASCADE`)
	if err != nil {
		return stats, nil, fmt.Errorf("清旧数据失败: %w", err)
	}

	// 媒体创作者：ParseDump 已经按名字并好，一位一条
	circleIDs := make(map[string]int64, len(dump.Circles))
	for i := range dump.Circles {
		c := &dump.Circles[i]
		var circleID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO media_creator (name, homepage_url) VALUES ($1, NULLIF($2, '')) RETURNING id`,
			c.Name, c.HomepageURL,
		).Scan(&circleID); err != nil {
			return stats, nil, fmt.Errorf("灌媒体创作者 %q 失败: %w", c.Name, err)
		}
		circleIDs[c.Name] = circleID
		stats.MediaCreators++

		if err := insertAliases(ctx, tx,
			`INSERT INTO media_creator_alias (media_creator_id, alias, language, source) VALUES ($1, $2, $3, 'crawler')
			 ON CONFLICT (media_creator_id, search_text) DO NOTHING`,
			circleID, "circle "+c.Name, c.Aliases, &stats, &problems); err != nil {
			return stats, nil, fmt.Errorf("灌圆 %q 的别名失败: %w", c.Name, err)
		}
		if err := insertPlatformIDs(ctx, tx,
			`INSERT INTO media_creator_platform (media_creator_id, platform, platform_author_id, url) VALUES ($1, $2, $3, NULLIF($4, ''))`,
			circleID, c.Platforms, &stats); err != nil {
			return stats, nil, fmt.Errorf("灌圆 %q 的平台身份失败: %w", c.Name, err)
		}
	}

	// 媒体。tag 名归一后唯一（表上的唯一索引）：map 按原文记，归一后才相同的另一种写法会走到
	// upsert，落回先来的那条
	tagIDs := make(map[string]int64) // tag 原文 -> id
	tagSeen := make(map[int64]bool)  // 数 tag 用：两个原文落同一条的只数一次
	mediaIDs := make(map[string]int64, len(dump.Media))
	for i := range dump.Media {
		m := &dump.Media[i]
		tagIDList := make([]int64, 0, len(m.Genres))
		for _, genre := range m.Genres {
			tagID, ok := tagIDs[genre]
			if !ok {
				if err := tx.QueryRow(ctx,
					`INSERT INTO tag (name) VALUES ($1)
					 ON CONFLICT (search_text) DO UPDATE SET updated_at = tag.updated_at
					 RETURNING id`, genre,
				).Scan(&tagID); err != nil {
					return stats, nil, fmt.Errorf("灌 tag %q 失败: %w", genre, err)
				}
				tagIDs[genre] = tagID
				if !tagSeen[tagID] {
					tagSeen[tagID] = true
					stats.Tags++
				}
			}
			tagIDList = append(tagIDList, tagID)
		}

		var mediaID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO media (media_creator_id, title, media_type, thumbnail_key) VALUES ($1, $2, $3, NULLIF($4, '')) RETURNING id`,
			circleIDs[m.Circle.Name], m.Title, m.MediaType, m.ThumbnailKey,
		).Scan(&mediaID); err != nil {
			return stats, nil, fmt.Errorf("灌媒体 %s 失败: %w", m.Key, err)
		}
		mediaIDs[m.Key] = mediaID
		stats.Media++

		if err := insertAliases(ctx, tx,
			`INSERT INTO media_alias (media_id, alias, language, source) VALUES ($1, $2, $3, 'crawler')
			 ON CONFLICT (media_id, search_text) DO NOTHING`,
			mediaID, "media "+m.Key, m.Aliases, &stats, &problems); err != nil {
			return stats, nil, fmt.Errorf("灌媒体 %s 的别名失败: %w", m.Key, err)
		}
		for _, tagID := range tagIDList {
			// 同一部作品挂了归一后相同的两个 tag，上面落回同一条，这里就来了两次
			if _, err := tx.Exec(ctx,
				`INSERT INTO media_tag (media_id, tag_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, mediaID, tagID); err != nil {
				return stats, nil, fmt.Errorf("灌媒体 %s 的 tag 失败: %w", m.Key, err)
			}
		}
		for _, d := range m.Downloads {
			// 表上的主键就是这三个。撞上的只剩地址相同、推广参数不同的两条，留先到的
			ct, err := tx.Exec(ctx,
				`INSERT INTO media_download (media_id, platform, url, affiliate_url) VALUES ($1, $2, $3, NULLIF($4, '')) ON CONFLICT DO NOTHING`,
				mediaID, d.Platform, d.URL, d.AffiliateURL)
			if err != nil {
				return stats, nil, fmt.Errorf("灌媒体 %s 的下载方式失败: %w", m.Key, err)
			}
			if ct.RowsAffected() > 0 {
				stats.Downloads++
			}
		}
	}

	// 脚本创作者：ParseDump 已经按账号并好，一位一条。平台身份和账号同行存（D33）：
	// (platform, author_id) 本身就是这条身份
	creatorIDs := make(map[creatorKey]int64, len(dump.Creators))
	for i := range dump.Creators {
		c := &dump.Creators[i]
		var creatorID int64
		if err := tx.QueryRow(ctx,
			`INSERT INTO script_creator (name, homepage_url) VALUES ($1, NULLIF($2, '')) RETURNING id`,
			c.Name, c.HomepageURL,
		).Scan(&creatorID); err != nil {
			return stats, nil, fmt.Errorf("灌脚本创作者 %q 失败: %w", c.Name, err)
		}
		creatorIDs[creatorKey{c.Platform, c.AuthorID}] = creatorID
		stats.ScriptCreators++

		if err := insertPlatformIDs(ctx, tx,
			`INSERT INTO script_creator_platform (script_creator_id, platform, platform_author_id, url) VALUES ($1, $2, $3, NULLIF($4, ''))`,
			creatorID, []PlatformID{{Platform: c.Platform, AuthorID: c.AuthorID, URL: c.URL}}, &stats); err != nil {
			return stats, nil, fmt.Errorf("灌脚本创作者 %q 的平台身份失败: %w", c.Name, err)
		}
		if err := insertAliases(ctx, tx,
			`INSERT INTO script_creator_alias (script_creator_id, alias, language, source) VALUES ($1, $2, $3, 'crawler')
			 ON CONFLICT (script_creator_id, search_text) DO NOTHING`,
			creatorID, "script_creator "+c.Platform+":"+c.AuthorID, c.Aliases, &stats, &problems); err != nil {
			return stats, nil, fmt.Errorf("灌脚本创作者 %q 的别名失败: %w", c.Name, err)
		}
	}

	type unitKey struct {
		scriptCreatorID int64
		mediaID         int64
	}
	unitIDs := make(map[unitKey]int64)
	for i := range dump.Posts {
		p := &dump.Posts[i]
		where := "post " + p.Platform + ":" + p.PlatformPostID
		creatorID := creatorIDs[creatorKey{p.ScriptCreator.Platform, p.ScriptCreator.AuthorID}]

		// 清单外的码丢掉记问题
		keptKinds := make([]string, 0, len(p.Kinds))
		for _, kind := range p.Kinds {
			if knownKinds[kind] {
				keptKinds = append(keptKinds, kind)
				continue
			}
			problems = append(problems, Problem{Where: where, Msg: fmt.Sprintf("脚本种类 %q 不在清单里，丢了", kind)})
		}

		var publishedAt *time.Time
		if p.PublishedAt != "" {
			if t, err := time.Parse(time.RFC3339, p.PublishedAt); err == nil {
				publishedAt = &t
			}
		}

		for _, key := range p.MediaKeys {
			uk := unitKey{creatorID, mediaIDs[key]}
			unitID, ok := unitIDs[uk]
			if !ok {
				if err := tx.QueryRow(ctx,
					`INSERT INTO script_unit (script_creator_id, media_id) VALUES ($1, $2) RETURNING id`,
					creatorID, mediaIDs[key],
				).Scan(&unitID); err != nil {
					return stats, nil, fmt.Errorf("灌脚本单元（%q × %s）失败: %w", p.ScriptCreator.Name, key, err)
				}
				unitIDs[uk] = unitID
				stats.ScriptUnits++
			}
			// 种类是单元级的（D56：单元记的是「提供了哪几种」），一个单元下几条帖各带一份，取并集。
			// 所以不能放在「单元刚建出来」那个分支里，那是第一条帖说了算
			for _, kind := range keptKinds {
				if _, err := tx.Exec(ctx,
					`INSERT INTO script_unit_kind (script_unit_id, kind) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
					unitID, kind); err != nil {
					return stats, nil, fmt.Errorf("灌脚本单元的种类失败: %w", err)
				}
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO post (script_unit_id, url, platform, is_paid, platform_post_id, published_at) VALUES ($1, $2, $3, $4, $5, $6)`,
				unitID, p.URL, p.Platform, *p.IsPaid, p.PlatformPostID, publishedAt,
			); err != nil {
				return stats, nil, fmt.Errorf("灌 %s 失败: %w", where, err)
			}
			stats.Posts++
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return stats, nil, fmt.Errorf("提交失败: %w", err)
	}
	return stats, problems, nil
}

// insertAliases 插一串别名，language 固定 en（v1 契约的简化，见 docs/backfill.md）。
// 完全相同的别名 ParseDump 已经去过重，这里撞上唯一索引的只剩归一后才相同的两条
// （「SC1」和「sc 1」）：留先到的那条，丢掉的记一条问题。
func insertAliases(ctx context.Context, tx pgx.Tx, stmt string, ownerID int64, where string, aliases []string, stats *Stats, problems *[]Problem) error {
	for _, alias := range aliases {
		ct, err := tx.Exec(ctx, stmt, ownerID, alias, "en")
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			*problems = append(*problems, Problem{Where: where, Msg: fmt.Sprintf("别名 %q 归一后和已有的重复，没灌", alias)})
			continue
		}
		stats.Aliases++
	}
	return nil
}

// insertPlatformIDs 插一串平台身份。同一位下同一个平台不会出现两次，ParseDump 已经拒了
func insertPlatformIDs(ctx context.Context, tx pgx.Tx, stmt string, ownerID int64, ids []PlatformID, stats *Stats) error {
	for _, id := range ids {
		if _, err := tx.Exec(ctx, stmt, ownerID, id.Platform, id.AuthorID, id.URL); err != nil {
			return err
		}
		stats.PlatformIDs++
	}
	return nil
}
