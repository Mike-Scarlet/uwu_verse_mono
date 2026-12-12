-- 只给开发环境的占位图生成器用（backend/cmd/seedthumbs，docs/image-host.md 11.5）。
-- 读接口不走这里的查询。

-- name: ListThumbnailKeys :many
-- 库里引用到的缩略图 key，去重。直接读表不读视图：隐藏的媒体也要有占位图
SELECT DISTINCT thumbnail_key
FROM media
WHERE thumbnail_key IS NOT NULL
ORDER BY thumbnail_key;
