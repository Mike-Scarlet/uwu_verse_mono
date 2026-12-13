// 占位图生成器（docs/image-host.md 11.5）：给样例数据引用的缩略图 key 逐个造一张占位图，
// 带指定的 key 传给本机的图床。只在开发环境用，由 scripts/dev-db.sh 在灌完数据后调用。
//
// 读三个环境变量，dev-db.sh 导出的就是 .env 里的：DATABASE_URL、IMAGE_HOST_URL、IMGHOST_TOKEN。
// -style 选样式：flat 是两层色块（默认，dev-db.sh 用的就是它）；standin 是按真实封面的统计造的替身封面，
// 评界面风格时用（看真实封面请对着回灌实验库，别截图给 AI 看）。不带参数重跑一遍就换回两层色块。
// 退出码：0 全部传完；1 出错；3 图床连不上（数据库那边不受影响，dev-db.sh 只提示不中断）
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	"github.com/mike-scarlet/uwuverse-backend/internal/seedthumbs"
)

// 图床没在跑时的退出码，dev-db.sh 认它
const exitImageHostDown = 3

// 样式名到生成函数
var styles = map[string]func(string) ([]byte, error){
	"flat":    seedthumbs.Placeholder,
	"standin": seedthumbs.StandIn,
}

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	var missing []string
	env := map[string]string{}
	for _, key := range []string{"DATABASE_URL", "IMAGE_HOST_URL", "IMGHOST_TOKEN"} {
		if os.Getenv(key) == "" {
			missing = append(missing, key)
		}
		env[key] = os.Getenv(key)
	}
	if len(missing) > 0 {
		logger.Error("缺环境变量", slog.Any("keys", missing))
		os.Exit(1)
	}

	style := flag.String("style", "flat", "占位图的样式：flat（两层色块）或 standin（替身封面）")
	flag.Parse()
	generate, ok := styles[*style]
	if !ok {
		logger.Error("不认识的样式", slog.String("style", *style))
		os.Exit(1)
	}

	if err := run(logger, env, *style, generate); err != nil {
		// 图床没起是开发时的常态，不算出错；别的失败才是
		if errors.Is(err, seedthumbs.ErrUnreachable) {
			logger.Warn("图床连不上，占位图没有上传", slog.Any("err", err))
			os.Exit(exitImageHostDown)
		}
		logger.Error("占位图上传失败", slog.Any("err", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger, env map[string]string, style string, generate func(string) ([]byte, error)) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	pool, err := pgxpool.New(ctx, env["DATABASE_URL"])
	if err != nil {
		return fmt.Errorf("连数据库失败: %w", err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("连数据库失败: %w", err)
	}

	uploader := seedthumbs.NewUploader(env["IMAGE_HOST_URL"], env["IMGHOST_TOKEN"], &http.Client{Timeout: 10 * time.Second})
	// 先探活再动手：图床没起时不白跑一趟数据库往后的活，dev-db.sh 也好提示
	if err := uploader.Check(ctx); err != nil {
		return err
	}

	keys, err := db.New(pool).ListThumbnailKeys(ctx)
	if err != nil {
		return fmt.Errorf("读缩略图 key 失败: %w", err)
	}
	for _, key := range keys {
		// sqlc 按列的可空性给的是指针；查询里已经排掉了 NULL，这里只是过类型
		if key == nil {
			continue
		}
		data, err := generate(*key)
		if err != nil {
			return err
		}
		if err := uploader.Upload(ctx, *key, data); err != nil {
			return err
		}
	}
	logger.Info("占位图已上传", slog.Int("count", len(keys)), slog.String("style", style))
	return nil
}
