-- tag（tag 页，D61）。tag 没有隐藏一说（表上没有 hidden 列），存在就能取。

-- name: GetTag :one
SELECT id, name
FROM tag
WHERE id = $1;

-- name: CountTagMedia :one
-- 挂这个 tag 的媒体有多少条，只数可见的（D30：隐藏的媒体、创作者隐藏了的都不算）
SELECT count(*)
FROM media_tag mt
JOIN visible_media vm ON vm.id = mt.media_id
WHERE mt.tag_id = $1;

-- name: ListTagMedia :many
-- 按收录时间倒序，同一时间 id 大的在前。和创作者页的媒体列表同一个口径
SELECT vm.id, vm.media_creator_id, vm.title, vm.media_type, vm.thumbnail_key, vm.created_at
FROM media_tag mt
JOIN visible_media vm ON vm.id = mt.media_id
WHERE mt.tag_id = $1
ORDER BY vm.created_at DESC, vm.id DESC
LIMIT $2 OFFSET $3;
