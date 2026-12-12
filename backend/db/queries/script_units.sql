-- 脚本单元块（ScriptUnitBlock）。都从 visible_script_unit 取：单元自己、它的媒体、
-- 媒体的创作者、它的脚本创作者，有一个隐藏了就不在视图里（D30）。
-- published_at 是单元下最早的 post 发布时间，post 都没有就是 NULL（D29）。
-- 「最新」一律按 COALESCE(published_at, created_at) 倒序，同一时间 id 大的在前。

-- name: CountScriptUnits :one
SELECT count(*)
FROM visible_script_unit;

-- name: ListScriptUnits :many
SELECT id, script_creator_id, media_id, created_at, published_at
FROM visible_script_unit
ORDER BY COALESCE(published_at, created_at) DESC, id DESC
LIMIT $1 OFFSET $2;

-- name: GetScriptUnit :one
SELECT id, script_creator_id, media_id, created_at, published_at
FROM visible_script_unit
WHERE id = $1;

-- name: ListScriptUnitsByMedia :many
SELECT id, script_creator_id, media_id, created_at, published_at
FROM visible_script_unit
WHERE media_id = $1
ORDER BY COALESCE(published_at, created_at) DESC, id DESC;

-- name: CountScriptCreatorMedia :one
-- 一个创作者在一个媒体上只有一个单元（默认方案 1），所以单元数就是媒体数
SELECT count(*)
FROM visible_script_unit
WHERE script_creator_id = $1;

-- name: ListScriptCreatorMedia :many
-- 一个媒体一张卡片，按这个创作者那个单元的发布时间排
SELECT id, script_creator_id, media_id, created_at, published_at
FROM visible_script_unit
WHERE script_creator_id = $1
ORDER BY COALESCE(published_at, created_at) DESC, id DESC
LIMIT $2 OFFSET $3;

-- name: ListScriptUnitKinds :many
-- 按清单里的顺序（script_kind.position）
SELECT k.script_unit_id, k.kind
FROM script_unit_kind k
JOIN script_kind s ON s.code = k.kind
WHERE k.script_unit_id = ANY($1::bigint[])
ORDER BY k.script_unit_id, s.position;

-- name: ListPosts :many
-- 按收录顺序。is_paid 取反就是接口给的 is_free（D55）
SELECT script_unit_id, url, platform, is_paid, published_at
FROM post
WHERE script_unit_id = ANY($1::bigint[])
ORDER BY created_at, id;
