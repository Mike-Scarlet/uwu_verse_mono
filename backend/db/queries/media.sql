-- 媒体卡片和媒体块（MediaCard、MediaBlock）。都从 visible_media 取，隐藏的媒体和
-- 名下创作者隐藏了的媒体不在视图里（D30）。

-- name: GetMedia :one
SELECT id, media_creator_id, title, media_type, thumbnail_key, created_at
FROM visible_media
WHERE id = $1;

-- name: ListMedia :many
-- 按一批 id 取，给脚本单元列表拼媒体卡片用
SELECT id, media_creator_id, title, media_type, thumbnail_key, created_at
FROM visible_media
WHERE id = ANY($1::bigint[]);

-- name: CountAllMedia :one
SELECT count(*) FROM visible_media;

-- name: ListAllMedia :many
-- 「最新媒体」页（D62）：全站可见的媒体，没挂脚本的也在。按收录时间倒序，同一时间 id 大的在前
SELECT id, media_creator_id, title, media_type, thumbnail_key, created_at
FROM visible_media
ORDER BY created_at DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: CountMediaByType :one
SELECT count(*)
FROM visible_media
WHERE media_type = $1;

-- name: ListMediaByType :many
-- 同 ListAllMedia，只挑一种类型（D62）。type 是契约枚举里的值，httpapi 先校验过
SELECT id, media_creator_id, title, media_type, thumbnail_key, created_at
FROM visible_media
WHERE media_type = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: CountMediaCreatorMedia :one
SELECT count(*)
FROM visible_media
WHERE media_creator_id = $1;

-- name: ListMediaCreatorMedia :many
-- 按收录时间倒序，同一时间 id 大的在前
SELECT id, media_creator_id, title, media_type, thumbnail_key, created_at
FROM visible_media
WHERE media_creator_id = $1
ORDER BY created_at DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: ListMediaTags :many
-- 按 tag 的 id 升序
SELECT mt.media_id, t.id AS tag_id, t.name
FROM media_tag mt
JOIN tag t ON t.id = mt.tag_id
WHERE mt.media_id = ANY($1::bigint[])
ORDER BY mt.tag_id;

-- name: ListMediaDownloads :many
-- 按平台名、地址升序。affiliate_url 是回填来的，没回填就是 NULL（D57）
SELECT media_id, platform, url, affiliate_url
FROM media_download
WHERE media_id = ANY($1::bigint[])
ORDER BY platform, url;

-- name: GetMediaPublishedAt :one
-- 媒体的平台发布时间（D29）：名下各单元的来源帖里最早的一条，和 visible_script_unit
-- 的 published_at 同一条规则，往上一层落到媒体。从可见单元的视图里取：页面上看不见的
-- 单元（隐藏的单元、作者隐藏了的）来源帖不替媒体定发布时间。没有单元、post 都没有
-- 发布时间时查不出行，上层当作 null。不写 min()：sqlc 会把 min 的结果当成不会为空
-- （视图注释里同一条理由）。
SELECT su.published_at
FROM visible_script_unit su
WHERE su.media_id = $1 AND su.published_at IS NOT NULL
ORDER BY su.published_at, su.id
LIMIT 1;
