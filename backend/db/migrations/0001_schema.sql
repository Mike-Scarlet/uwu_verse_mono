-- 第 2 步建表。对应 docs/architecture.md 第 7 节存储结构和已定决策：
-- D24 别名表 / D29 时间 / D30 隐藏状态 / D31 图床 key / D32 post 字段 /
-- D33 平台作者 id / 默认方案 1 唯一键（待评）/ D36 归一函数写在 SQL 里。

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
-- 首页「最新」按收录时间排（D29）
CREATE INDEX script_unit_created_at_idx ON script_unit (created_at DESC);

-- ── post（挂在单元上，不是独立实体，第 5 节）──────────────────
CREATE TABLE post (
    id               bigserial PRIMARY KEY,
    script_unit_id   bigint NOT NULL REFERENCES script_unit (id) ON DELETE CASCADE,
    url              text NOT NULL,
    platform         text NOT NULL,
    tiers            text[] NOT NULL DEFAULT '{}', -- D32：档位名列表；空 = 免费
    platform_post_id text, -- D32：平台上的 post id，爬虫重交时靠它去重
    published_at     timestamptz, -- D29：平台上的发布时间，可缺
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    -- 默认方案 1：地址只在同一个单元内唯一（合集帖的 post 行在多个单元下各有一条）
    UNIQUE (script_unit_id, url),
    -- D32：同一单元同一平台，post id 唯一
    UNIQUE (script_unit_id, platform, platform_post_id)
);

-- ── 下载方式（媒体的列表字段，第 7 节）──────────────────────
CREATE TABLE media_download (
    media_id bigint NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    platform text NOT NULL,
    url      text NOT NULL, -- 干净地址，affiliate 由 Go 拼（第 12 节明确推迟的）
    PRIMARY KEY (media_id, platform, url)
);

-- ── 别名 ×3（D24，三张结构相同）──────────────────────────────
-- source 区分爬来的和人工填的：人工条目不允许被下一次抓取冲掉
CREATE TABLE media_creator_alias (
    id               bigserial PRIMARY KEY,
    media_creator_id bigint NOT NULL REFERENCES media_creator (id) ON DELETE CASCADE,
    alias            text NOT NULL,
    search_text      text GENERATED ALWAYS AS (normalize_text(alias)) STORED,
    language         text NOT NULL DEFAULT 'en',
    source           text NOT NULL CHECK (source IN ('crawler', 'manual'))
);
CREATE INDEX media_creator_alias_owner_idx ON media_creator_alias (media_creator_id);

CREATE TABLE media_alias (
    id          bigserial PRIMARY KEY,
    media_id    bigint NOT NULL REFERENCES media (id) ON DELETE CASCADE,
    alias       text NOT NULL,
    search_text text GENERATED ALWAYS AS (normalize_text(alias)) STORED,
    language    text NOT NULL DEFAULT 'en',
    source      text NOT NULL CHECK (source IN ('crawler', 'manual'))
);
CREATE INDEX media_alias_owner_idx ON media_alias (media_id);

CREATE TABLE script_creator_alias (
    id                bigserial PRIMARY KEY,
    script_creator_id bigint NOT NULL REFERENCES script_creator (id) ON DELETE CASCADE,
    alias             text NOT NULL,
    search_text       text GENERATED ALWAYS AS (normalize_text(alias)) STORED,
    language          text NOT NULL DEFAULT 'en',
    source            text NOT NULL CHECK (source IN ('crawler', 'manual'))
);
CREATE INDEX script_creator_alias_owner_idx ON script_creator_alias (script_creator_id);

-- ── 平台作者 id（D33）：爬虫找已有记录、创作者账号认领靠它 ────
-- 两类创作者各一张；同一个平台账号可以在两边各有一条身份
CREATE TABLE media_creator_platform (
    media_creator_id   bigint NOT NULL REFERENCES media_creator (id) ON DELETE CASCADE,
    platform           text NOT NULL,
    platform_author_id text NOT NULL,
    PRIMARY KEY (media_creator_id, platform),
    UNIQUE (platform, platform_author_id)
);

CREATE TABLE script_creator_platform (
    script_creator_id  bigint NOT NULL REFERENCES script_creator (id) ON DELETE CASCADE,
    platform           text NOT NULL,
    platform_author_id text NOT NULL,
    PRIMARY KEY (script_creator_id, platform),
    UNIQUE (platform, platform_author_id)
);

-- +goose Down
DROP TABLE script_creator_platform;
DROP TABLE media_creator_platform;
DROP TABLE script_creator_alias;
DROP TABLE media_alias;
DROP TABLE media_creator_alias;
DROP TABLE media_download;
DROP TABLE post;
DROP TABLE script_unit;
DROP TABLE media_tag;
DROP TABLE tag;
DROP TABLE media;
DROP TABLE script_creator;
DROP TABLE media_creator;
DROP FUNCTION normalize_text;
