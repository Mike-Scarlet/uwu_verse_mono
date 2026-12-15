-- 第 2 步建表。对应 docs/architecture.md 第 7 节存储结构和已定决策：
-- D24 别名表 / D29 时间 / D30 隐藏状态 / D31 图床 key / D32、D55 post 的字段 /
-- D33 平台作者 id（行上带各平台主页） / D56 脚本种类 / D57 推广地址 /
-- 默认方案 1 唯一键（待评）/ D36 归一函数写在 SQL 里 / D18、D20 搜索的索引（第 6 步）。
-- 末尾的两个视图给读接口用（第 4 步），不是新的记录。

-- +goose Up

-- 归一函数（D36）：检索文本列的生成列用它，查询词也用它。
-- 规则：转小写、全角转半角、各种连字符统一，最后去掉空白和连字符。
-- SSIS-001 / ssis001 / ＳＳＩＳ－００１ / "ssis 001" 都归一成 ssis001。
-- 必须保持 IMMUTABLE：生成列只接受无副作用的纯函数。
CREATE FUNCTION normalize_text(t text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT regexp_replace(
        translate(
            lower(t),
            '０１２３４５６７８９ＡＢＣＤＥＦＧＨＩＪＫＬＭＮＯＰＱＲＳＴＵＶＷＸＹＺａｂｃｄｅｆｇｈｉｊｋｌｍｎｏｐｑｒｓｔｕｖｗｘｙｚ　‐‑‒–—―−－',
            '0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz----------'
        ),
        '[[:space:]-]+', '', 'g'
    )
$$;

-- 搜索用的 LIKE 模式（D18、D20）：查询词先归一，再包上通配符——包含就算命中，不要求从头匹配。
-- 顺手把查询词里的 % _ \ 转义掉：normalize_text 不动这三个字符，不转义的话搜「100%」会把整表匹配上。
-- 同样必须 IMMUTABLE。
CREATE FUNCTION search_pattern(q text) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT '%' || replace(replace(replace(normalize_text(q), '\', '\\'), '%', '\%'), '_', '\_') || '%'
$$;

-- pg_trgm 扩展（D18）：检索文本列的 LIKE 靠它走索引。postgres:16-alpine 自带（1.6），
-- 库的角色是超级用户，开发库、测试库、回灌库都建得上
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ── 媒体创作者 ──────────────────────────────────────────────
CREATE TABLE media_creator (
    id           bigserial PRIMARY KEY,
    name         text NOT NULL,
    homepage_url text,
    hidden       boolean NOT NULL DEFAULT false,   -- D30
    created_at   timestamptz NOT NULL DEFAULT now(), -- D29
    updated_at   timestamptz NOT NULL DEFAULT now(),
    search_text  text GENERATED ALWAYS AS (normalize_text(name)) STORED
);
-- 搜索（D18）：检索文本列建 pg_trgm 索引，LIKE '%词%' 走得了索引
CREATE INDEX media_creator_search_text_idx ON media_creator USING gin (search_text gin_trgm_ops);

-- ── 脚本创作者（和媒体创作者互不关联，第 5 节）──────────────
CREATE TABLE script_creator (
    id           bigserial PRIMARY KEY,
    name         text NOT NULL,
    homepage_url text,
    hidden       boolean NOT NULL DEFAULT false,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    search_text  text GENERATED ALWAYS AS (normalize_text(name)) STORED
);
CREATE INDEX script_creator_search_text_idx ON script_creator USING gin (search_text gin_trgm_ops);

-- ── 媒体 ────────────────────────────────────────────────────
CREATE TABLE media (
    id               bigserial PRIMARY KEY,
    media_creator_id bigint NOT NULL REFERENCES media_creator (id),
    title            text NOT NULL,
    media_type       text NOT NULL CHECK (media_type IN ('video', 'audio')),
    thumbnail_key    text, -- D31：图床 key，可缺（样例里留缺缩略图的边界）
    hidden           boolean NOT NULL DEFAULT false,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    search_text      text GENERATED ALWAYS AS (normalize_text(title)) STORED
);
CREATE INDEX media_media_creator_id_idx ON media (media_creator_id);
CREATE INDEX media_search_text_idx ON media USING gin (search_text gin_trgm_ops);

-- ── tag（独立存一份，被媒体引用，第 7 节）────────────────────
CREATE TABLE tag (
    id          bigserial PRIMARY KEY,
    name        text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    search_text text GENERATED ALWAYS AS (normalize_text(name)) STORED
);
-- 默认方案 1：tag 名归一后唯一
CREATE UNIQUE INDEX tag_search_text_key ON tag (search_text);

CREATE TABLE media_tag (
    media_id bigint NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    tag_id   bigint NOT NULL REFERENCES tag (id) ON DELETE CASCADE,
    PRIMARY KEY (media_id, tag_id)
);
CREATE INDEX media_tag_tag_id_idx ON media_tag (tag_id);

-- ── 基础脚本单元 ────────────────────────────────────────────
CREATE TABLE script_unit (
    id                bigserial PRIMARY KEY,
    script_creator_id bigint NOT NULL REFERENCES script_creator (id),
    media_id          bigint NOT NULL REFERENCES media (id),
    hidden            boolean NOT NULL DEFAULT false,
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now(),
    -- 默认方案 1：一个单元 = 一个脚本创作者 × 一个媒体
    UNIQUE (script_creator_id, media_id)
);
CREATE INDEX script_unit_media_id_idx ON script_unit (media_id);

-- ── post（挂在单元上，不是独立实体，第 5 节）──────────────────
CREATE TABLE post (
    id               bigserial PRIMARY KEY,
    script_unit_id   bigint NOT NULL REFERENCES script_unit (id) ON DELETE CASCADE,
    url              text NOT NULL,
    platform         text NOT NULL,
    is_paid          boolean NOT NULL DEFAULT false, -- D55：帖子里有要付费档才看得到的分节就是付费。
                                                      -- 爬虫判，后端只存结果；档位名和价格会变，不存
    platform_post_id text, -- D32：平台上的 post id，爬虫重交时靠它去重
    published_at     timestamptz, -- D29：平台上的发布时间，可缺
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    -- 默认方案 1：地址只在同一个单元内唯一（合集帖的 post 行在多个单元下各有一条）
    UNIQUE (script_unit_id, url),
    -- D32：同一单元同一平台，post id 唯一
    UNIQUE (script_unit_id, platform, platform_post_id)
);
-- 「最新」按每个单元下最早的发布时间排（D29）。发布时间在 post 上，单元上不另存；
-- 按单元找最早的那条走这个索引
CREATE INDEX post_script_unit_published_idx ON post (script_unit_id, published_at);

-- ── 脚本种类（D56）：站点定的一份清单，脚本单元引用它 ───────────
-- 记的是「这个单元提供了哪几种脚本」。短码和播放器的轴短码是同一套（L0 / CYC / PST）。
-- 站里按短码存，不按序号存：清单以后会加，和播放器各存各的序号迟早对不上。
-- position 是展示顺序，新种类加在末尾。
CREATE TABLE script_kind (
    code     text PRIMARY KEY,
    position integer NOT NULL UNIQUE
);

-- 清单本身是站点定的基础数据（D56），放迁移里不放 seed：生产只跑迁移不灌 seed，也要有这份清单
INSERT INTO script_kind (code, position) VALUES
    ('L0',  1),  -- funscript
    ('CYC', 2),  -- Vorze 旋转
    ('PST', 3);  -- Vorze 活塞

-- 单元和种类的多对多。用子表不用数组字段，理由同 D24：以后创作者账号能自己改，
-- 到时要能区分爬来的和人工填的。
CREATE TABLE script_unit_kind (
    script_unit_id bigint NOT NULL REFERENCES script_unit (id) ON DELETE CASCADE,
    kind           text NOT NULL REFERENCES script_kind (code),
    PRIMARY KEY (script_unit_id, kind)
);

-- ── 下载方式（媒体的列表字段，第 7 节）──────────────────────
CREATE TABLE media_download (
    media_id       bigint NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    platform       text NOT NULL,
    url            text NOT NULL, -- 原始的干净地址
    affiliate_url  text, -- D57：带推广参数的完整地址，单独一列，站长回填；没回填就是 NULL
    PRIMARY KEY (media_id, platform, url)
);

-- ── 别名 ×4（D24，四张结构相同；tag 的多语言也走别名，D25）────
-- source 区分爬来的和人工填的：人工条目不允许被下一次抓取冲掉
CREATE TABLE media_creator_alias (
    id               bigserial PRIMARY KEY,
    media_creator_id bigint NOT NULL REFERENCES media_creator (id) ON DELETE CASCADE,
    alias            text NOT NULL,
    search_text      text GENERATED ALWAYS AS (normalize_text(alias)) STORED,
    language         text NOT NULL DEFAULT 'en',
    source           text NOT NULL CHECK (source IN ('crawler', 'manual')),
    -- 同一条记录下归一后相同的别名不重复。这个约束自带的索引也管按所属记录查别名，不再单建索引
    UNIQUE (media_creator_id, search_text)
);

CREATE TABLE media_alias (
    id          bigserial PRIMARY KEY,
    media_id    bigint NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    alias       text NOT NULL,
    search_text text GENERATED ALWAYS AS (normalize_text(alias)) STORED,
    language    text NOT NULL DEFAULT 'en',
    source      text NOT NULL CHECK (source IN ('crawler', 'manual')),
    UNIQUE (media_id, search_text)
);

CREATE TABLE script_creator_alias (
    id                bigserial PRIMARY KEY,
    script_creator_id bigint NOT NULL REFERENCES script_creator (id) ON DELETE CASCADE,
    alias             text NOT NULL,
    search_text       text GENERATED ALWAYS AS (normalize_text(alias)) STORED,
    language          text NOT NULL DEFAULT 'en',
    source            text NOT NULL CHECK (source IN ('crawler', 'manual')),
    UNIQUE (script_creator_id, search_text)
);

-- tag 的多语言（D25）：name 存抓来的原文，翻译/别的写法是别名。
-- 展示按当前 URL 语言取别名，取不到回退原文。
CREATE TABLE tag_alias (
    id          bigserial PRIMARY KEY,
    tag_id      bigint NOT NULL REFERENCES tag (id) ON DELETE CASCADE,
    alias       text NOT NULL,
    search_text text GENERATED ALWAYS AS (normalize_text(alias)) STORED,
    language    text NOT NULL DEFAULT 'en',
    source      text NOT NULL CHECK (source IN ('crawler', 'manual')),
    UNIQUE (tag_id, search_text)
);
-- 别名表的搜索索引（D20：搜索连同别名）。tag_alias 先不建：tag 不在搜索范围里，
-- 等 tag 页做出来放开搜索再加
CREATE INDEX media_creator_alias_search_text_idx ON media_creator_alias USING gin (search_text gin_trgm_ops);
CREATE INDEX media_alias_search_text_idx ON media_alias USING gin (search_text gin_trgm_ops);
CREATE INDEX script_creator_alias_search_text_idx ON script_creator_alias USING gin (search_text gin_trgm_ops);

-- ── 平台作者 id（D33）：爬虫找已有记录、创作者账号认领靠它 ────
-- 两类创作者各一张；同一个平台账号可以在两边各有一条身份。
-- 一平台一条身份，该平台的主页 url 存同一行：Fanbox/Patreon 是 vanity 名，
-- 光有作者 id 推不出来（Fantia 的 /fanclubs/{id} 只是恰好能推，不特殊对待）。
-- 可空：爬虫可能只拿到 id，还没访问过主页。
CREATE TABLE media_creator_platform (
    media_creator_id   bigint NOT NULL REFERENCES media_creator (id) ON DELETE CASCADE,
    platform           text NOT NULL,
    platform_author_id text NOT NULL,
    url                text,
    PRIMARY KEY (media_creator_id, platform),
    UNIQUE (platform, platform_author_id)
);

CREATE TABLE script_creator_platform (
    script_creator_id  bigint NOT NULL REFERENCES script_creator (id) ON DELETE CASCADE,
    platform           text NOT NULL,
    platform_author_id text NOT NULL,
    url                text,
    PRIMARY KEY (script_creator_id, platform),
    UNIQUE (platform, platform_author_id)
);

-- ── 读接口用的两个视图（D30）：什么叫「可见」只在这里写一遍 ──
-- 一条记录隐藏了，读接口一律不返回，连带着它也不返回：媒体带着媒体创作者，
-- 脚本单元带着媒体和脚本创作者。查询一律从视图取，隐藏规则不在各处重复。
CREATE VIEW visible_media AS
SELECT m.id, m.media_creator_id, m.title, m.media_type, m.thumbnail_key, m.created_at
FROM media m
JOIN media_creator c ON c.id = m.media_creator_id
WHERE NOT m.hidden AND NOT c.hidden;

-- published_at：单元下最早的 post 发布时间，post 都没有发布时间就是 NULL（D29）。
-- 「最新」按 COALESCE(published_at, created_at) 排，各处的查询自己写。
-- 写成取第一条有发布时间的 post，不写 min()：sqlc 会把 min() 的结果当成不会为空，
-- 生成出来的类型扫不了 NULL，而且不报错。NULLS LAST 正好走索引的顺序。
CREATE VIEW visible_script_unit AS
SELECT u.id, u.script_creator_id, u.media_id, u.created_at,
       (SELECT p.published_at
          FROM post p
         WHERE p.script_unit_id = u.id
         ORDER BY p.published_at NULLS LAST, p.id
         LIMIT 1) AS published_at
FROM script_unit u
JOIN visible_media m ON m.id = u.media_id
JOIN script_creator sc ON sc.id = u.script_creator_id
WHERE NOT u.hidden AND NOT sc.hidden;

-- +goose Down
DROP VIEW visible_script_unit;
DROP VIEW visible_media;
DROP TABLE script_creator_platform;
DROP TABLE media_creator_platform;
DROP TABLE script_creator_alias;
DROP TABLE media_alias;
DROP TABLE tag_alias;
DROP TABLE media_creator_alias;
DROP TABLE media_download;
DROP TABLE post;
DROP TABLE script_unit_kind;
DROP TABLE script_kind;
DROP TABLE script_unit;
DROP TABLE media_tag;
DROP TABLE tag;
DROP TABLE media;
DROP TABLE script_creator;
DROP TABLE media_creator;
-- 这两样是第 6 步后加的：停在旧版上的库还没有它们，回滚时要容得下（IF EXISTS）
DROP FUNCTION IF EXISTS search_pattern;
DROP FUNCTION normalize_text;
-- 扩展放最后：用它的索引都随表删干净了，才轮到它
DROP EXTENSION IF EXISTS pg_trgm;
