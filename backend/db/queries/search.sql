-- 搜索（D20）：作品名（含番号）、两类创作者的名字，连同别名。查询词在这里归一（D36），三条形状相同。
-- 可见性照旧：媒体走 visible_media 视图，创作者各自的查询里带着「没隐藏」（D30）。
-- 视图没露 search_text，所以媒体接回表上取。
-- 排序（D35）：按 pg_trgm 的相似度倒序，相同的 id 小的在前。归一后和查询词完全相同的相似度必然是 1，
-- 自然排最前，不另设档。名字和别名都命中的取高的那个（GROUP BY 后取 max），一条记录只出一次。
-- 查询词归一后是空的（比如「---」）一条也不出：少了这个条件，模式是 %%，会把整表匹配上。
-- 只取 id：卡片和摘要由业务层按 id 另取，和列表接口同一套拼法。

-- name: SearchMedia :many
WITH hit AS (
    SELECT v.id, similarity(m.search_text, normalize_text(sqlc.arg(q)))::real AS score
    FROM media m
    JOIN visible_media v ON v.id = m.id
    WHERE normalize_text(sqlc.arg(q)) <> '' AND m.search_text LIKE search_pattern(sqlc.arg(q))
    UNION ALL
    SELECT v.id, similarity(a.search_text, normalize_text(sqlc.arg(q)))::real
    FROM media_alias a
    JOIN visible_media v ON v.id = a.media_id
    WHERE normalize_text(sqlc.arg(q)) <> '' AND a.search_text LIKE search_pattern(sqlc.arg(q))
)
SELECT id FROM hit GROUP BY id ORDER BY max(score) DESC, id LIMIT sqlc.arg(max_rows);

-- name: SearchMediaCreators :many
WITH hit AS (
    SELECT c.id, similarity(c.search_text, normalize_text(sqlc.arg(q)))::real AS score
    FROM media_creator c
    WHERE NOT c.hidden AND normalize_text(sqlc.arg(q)) <> '' AND c.search_text LIKE search_pattern(sqlc.arg(q))
    UNION ALL
    SELECT c.id, similarity(a.search_text, normalize_text(sqlc.arg(q)))::real
    FROM media_creator_alias a
    JOIN media_creator c ON c.id = a.media_creator_id
    WHERE NOT c.hidden AND normalize_text(sqlc.arg(q)) <> '' AND a.search_text LIKE search_pattern(sqlc.arg(q))
)
SELECT id FROM hit GROUP BY id ORDER BY max(score) DESC, id LIMIT sqlc.arg(max_rows);

-- name: SearchScriptCreators :many
WITH hit AS (
    SELECT c.id, similarity(c.search_text, normalize_text(sqlc.arg(q)))::real AS score
    FROM script_creator c
    WHERE NOT c.hidden AND normalize_text(sqlc.arg(q)) <> '' AND c.search_text LIKE search_pattern(sqlc.arg(q))
    UNION ALL
    SELECT c.id, similarity(a.search_text, normalize_text(sqlc.arg(q)))::real
    FROM script_creator_alias a
    JOIN script_creator c ON c.id = a.script_creator_id
    WHERE NOT c.hidden AND normalize_text(sqlc.arg(q)) <> '' AND a.search_text LIKE search_pattern(sqlc.arg(q))
)
SELECT id FROM hit GROUP BY id ORDER BY max(score) DESC, id LIMIT sqlc.arg(max_rows);
