// 回灌实验的灌库命令，契约和用法见 docs/backfill.md。爬虫侧导出 JSON，这里整库替换式
// 灌进实验库 uwuverse_crawler。
//
// 读环境变量 CRAWLER_DATABASE_URL（.env 里有默认值，跑之前照 README「本机跑起来」导一遍）；
// DATABASE_URL 也设着的话，两个库名一样就拒绝——回灌只进实验库，开发库是样例数据的地盘。
//
// 用法（在 backend/ 里跑）：go run ./cmd/backfill -file ../crawler/data/backfill.json
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mike-scarlet/uwuverse-backend/internal/backfill"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	file := flag.String("file", "", "爬虫侧导出的 JSON 文件路径")
	flag.Parse()
	if *file == "" {
		logger.Error("缺 -file，例：-file ../crawler/data/backfill.json（在 backend/ 里跑）")
		os.Exit(1)
	}

	crawlerURL := os.Getenv("CRAWLER_DATABASE_URL")
	if crawlerURL == "" {
		logger.Error("缺环境变量", slog.Any("keys", []string{"CRAWLER_DATABASE_URL"}))
		os.Exit(1)
	}
	// 防呆：两个变量指到同一个库说明配置错了，灌进去就冲了开发库
	if devURL := os.Getenv("DATABASE_URL"); devURL != "" && dbName(crawlerURL) == dbName(devURL) {
		logger.Error("CRAWLER_DATABASE_URL 和 DATABASE_URL 是同一个库：回灌只进实验库，开发库是样例数据的地盘")
		os.Exit(1)
	}

	data, err := os.ReadFile(*file)
	if err != nil {
		logger.Error("读文件失败", slog.Any("err", err))
		os.Exit(1)
	}

	dump, problems, err := backfill.ParseDump(data)
	if err != nil {
		logger.Error("文件没过校验，整份没灌", slog.String("file", *file))
		// 契约违例是一次收全的，逐条打出来；别的错误（不是合法的 JSON）只有一条
		var vs backfill.Violations
		if errors.As(err, &vs) {
			for _, v := range vs {
				logger.Error("契约违例", slog.String("err", v.Error()))
			}
		} else {
			logger.Error("契约违例", slog.String("err", err.Error()))
		}
		os.Exit(1)
	}
	for _, p := range problems {
		logger.Warn("降级处理", slog.String("where", p.Where), slog.String("msg", p.Msg))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, crawlerURL)
	if err != nil {
		logger.Error("连实验库失败", slog.Any("err", err))
		os.Exit(1)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		logger.Error("连实验库失败（实验库建了吗？bash scripts/dev-db-crawler.sh）", slog.Any("err", err))
		os.Exit(1)
	}

	stats, ingestProblems, err := backfill.Ingest(ctx, pool, dump)
	if err != nil {
		logger.Error("灌库失败，实验库保持上一份", slog.Any("err", err))
		os.Exit(1)
	}
	for _, p := range ingestProblems {
		logger.Warn("降级处理", slog.String("where", p.Where), slog.String("msg", p.Msg))
	}

	logger.Info("灌完了（整库替换，看页面照 README「本机跑起来」用 CRAWLER_DATABASE_URL 起后端）",
		slog.Int("media_creators", stats.MediaCreators),
		slog.Int("media", stats.Media),
		slog.Int("script_creators", stats.ScriptCreators),
		slog.Int("script_units", stats.ScriptUnits),
		slog.Int("posts", stats.Posts),
		slog.Int("tags", stats.Tags),
		slog.Int("aliases", stats.Aliases),
		slog.Int("platform_ids", stats.PlatformIDs),
		slog.Int("downloads", stats.Downloads),
	)
}

// dbName 从连接串里取库名，只用来跟开发库的库名对暗号
func dbName(conn string) string {
	u, err := url.Parse(conn)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(u.Path, "/")
}
