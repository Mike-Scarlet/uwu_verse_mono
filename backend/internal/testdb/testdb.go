// Package testdb 给集成测试备数据库。
//
// 用的是本机 compose 起的那个 PostgreSQL 容器（和开发库是同一个），但在里面单开一个
// <开发库名>_test 的库，和开发库互不影响。每次 Setup 都把它清空，从迁移和样例数据重建，
// 所以测试看到的永远是仓库里现在这一份表结构和数据，不依赖谁先跑过 dev-db.sh。
//
// 只认回环地址上的库，别的地址直接报错：Setup 会清库。
// 一次 go test 里只能有一个包用它：两个包同时 Setup 会互相清库。读接口的测试都放在
// internal/httpapi 这一个包里。
package testdb

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

// Setup 返回连着测试库的连接池。数据库地址取自环境变量 DATABASE_URL，和后端自己用的是同一个，
// 只是把库名换成 <库名>_test。
func Setup(ctx context.Context) (*pgxpool.Pool, error) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return nil, errors.New("DATABASE_URL 没设。测试要连本机 compose 的库：bash scripts/test-backend.sh")
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	if !isLoopback(cfg.ConnConfig.Host) {
		return nil, fmt.Errorf("只对回环地址上的库跑测试，DATABASE_URL 指向的是 %q", cfg.ConnConfig.Host)
	}

	testName := cfg.ConnConfig.Database + "_test"
	if err := createDatabase(ctx, cfg.ConnConfig, testName); err != nil {
		return nil, err
	}

	testCfg := cfg.Copy()
	testCfg.ConnConfig.Database = testName
	pool, err := pgxpool.NewWithConfig(ctx, testCfg)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", testName, err)
	}
	if err := rebuild(ctx, pool, testCfg.ConnConfig); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// isLoopback：主机名是 localhost，或者是回环地址。
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// createDatabase 建测试库，已经有过就什么都不做。连的是开发库，只执行一条 CREATE DATABASE。
func createDatabase(ctx context.Context, conn *pgx.ConnConfig, name string) error {
	admin, err := pgx.ConnectConfig(ctx, conn)
	if err != nil {
		return fmt.Errorf("connect to %s: %w", conn.Database, err)
	}
	defer func() { _ = admin.Close(ctx) }()

	var exists bool
	err = admin.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)`, name).Scan(&exists)
	if err != nil {
		return fmt.Errorf("look up database %s: %w", name, err)
	}
	if exists {
		return nil
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		return fmt.Errorf("create database %s: %w", name, err)
	}
	return nil
}

// rebuild 把测试库清空，再灌上表结构和样例数据。
func rebuild(ctx context.Context, pool *pgxpool.Pool, conn *pgx.ConnConfig) error {
	// 清掉整个 schema 再建回来，等于一个空库。goose 的版本表也一起清掉
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		return fmt.Errorf("reset %s: %w", conn.Database, err)
	}
	return migrate(ctx, conn)
}

// migrate 用 goose 灌表结构和样例数据，和 scripts/dev-db.sh 用的是同一批文件、同一个版本，
// 区别只在那边走命令行、这边走库。
func migrate(ctx context.Context, conn *pgx.ConnConfig) error {
	root, err := backendRoot()
	if err != nil {
		return err
	}
	sqlDB := stdlib.OpenDB(*conn)
	defer func() { _ = sqlDB.Close() }()
	quiet := goose.WithSlog(slog.New(slog.NewTextHandler(io.Discard, nil)))

	migrations, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS(filepath.Join(root, "db", "migrations")), quiet)
	if err != nil {
		return fmt.Errorf("new migration provider: %w", err)
	}
	if _, err := migrations.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}

	// 样例数据不是迁移，不记版本。同 dev-db.sh 的 -no-versioning
	seed, err := fs.Sub(os.DirFS(filepath.Join(root, "db")), "seed")
	if err != nil {
		return fmt.Errorf("open seed directory: %w", err)
	}
	seeder, err := goose.NewProvider(goose.DialectPostgres, sqlDB, seed, goose.WithDisableVersioning(true), quiet)
	if err != nil {
		return fmt.Errorf("new seed provider: %w", err)
	}
	if _, err := seeder.Up(ctx); err != nil {
		return fmt.Errorf("apply seed: %w", err)
	}
	return nil
}

// backendRoot 是 backend/ 目录的绝对路径。按这个文件自己的位置算，不依赖从哪个目录起 go test。
func backendRoot() (string, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("cannot locate testdb package")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..")), nil
}
