-- 两类创作者的摘要（CreatorSummary）。两张表结构相同、互不关联（第 5 节），各写一份。
-- 平台入口只列抓到了主页地址的行，没抓到的不列（D33）。

-- name: GetMediaCreator :one
SELECT id, name, homepage_url
FROM media_creator
WHERE id = $1 AND NOT hidden;

-- name: ListMediaCreators :many
SELECT id, name, homepage_url
FROM media_creator
WHERE id = ANY($1::bigint[]) AND NOT hidden;

-- name: ListMediaCreatorPlatforms :many
SELECT media_creator_id, platform, url
FROM media_creator_platform
WHERE media_creator_id = ANY($1::bigint[]) AND url IS NOT NULL
ORDER BY media_creator_id, platform;

-- name: GetScriptCreator :one
SELECT id, name, homepage_url
FROM script_creator
WHERE id = $1 AND NOT hidden;

-- name: ListScriptCreators :many
SELECT id, name, homepage_url
FROM script_creator
WHERE id = ANY($1::bigint[]) AND NOT hidden;

-- name: ListScriptCreatorPlatforms :many
SELECT script_creator_id, platform, url
FROM script_creator_platform
WHERE script_creator_id = ANY($1::bigint[]) AND url IS NOT NULL
ORDER BY script_creator_id, platform;
