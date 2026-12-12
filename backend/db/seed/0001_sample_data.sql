-- 第 2 步的样例数据（D39）。先用编的，只为让读侧有东西可列：够翻两页以上，够走两条创作者路径。
-- 这不是迁移：文件名前的数字只是 goose 要求的格式，不记版本。只由 scripts/dev-db.sh 在空库上灌，线上不跑这个目录。
-- 手动灌：goose -dir backend/db/seed -no-versioning postgres "$DATABASE_URL" up
--
-- id 全部写死，测试可以直接引用。D39 的边界情况各在哪：
--   一个媒体多个作者        media 2（Dave、Erin 各一个单元）；13、23、…、63 上还有 Grace 的单元
--   同一个脚本发在两个平台  script_unit 4（一条 Fantia post，一条 Fanbox post，Fantia 那条发得早）
--   合集帖                  post 6 和 7：同一条 post 同时挂在 script_unit 5 和 6 下
--   SSIS-001 / ssis001      media 1：标题是 SSIS-001，别名是 ssis001，归一后都含 ssis001
--   缺缩略图                media 6；20、30、…、110 也没有
--   隐藏记录                media_creator 4、script_creator 5、media 8、script_unit 10
--   名下什么都没有          media_creator 6、script_creator 6：列表本来是空的，第 1 页照常返回（D52）
--   推广地址                media 1 的两条下载方式有 affiliate_url，media 6 的没有；
--                          批量的媒体里 id 是 10 的倍数的有（D57）
--   付费还是免费            post 1、5、8、10–13 免费；2–4、6、7、9 付费（D55）
--   脚本种类                script_unit 1、4、10、12 三种全有；2、5、6、9 是 L0 加 PST；3、8、11 只有 L0；
--                          7 没有，认不出来（D56）
--   可缺的字段              没有平台 id：media_creator 5、script_creator 3；没有主页：media_creator 5、
--                          script_creator 3；没有下载方式：media 4 起的手写行；没有 post id、没有发布时间：
--                          post 13，它所在的单元排「最新」时按收录时间算；没有脚本：media 11
--
-- 数量：媒体创作者 6，脚本创作者 6，媒体 112，脚本单元 118，post 119。首页每页按 50 条算也有 3 页；
-- Dave 写过 65 个媒体，Alice 有 63 个媒体，两边的列表页都够翻两页。

-- +goose Up

-- ── tag ──────────────────────────────────────────────────────
-- name 存抓来的原文（Fantia 的 tag 多为日文，也允许英文原样）；翻译走 tag_alias
INSERT INTO tag (id, name) VALUES
    (1, '4K'),
    (2, 'VR'),
    (3, 'Audio'),
    (4, 'Compilation'),
    (5, 'Cosplay'),
    (6, 'English Subtitles'),
    (7, 'Japanese'),
    (8, '耳かき');

-- ── 媒体创作者 ────────────────────────────────────────────────
INSERT INTO media_creator (id, name, homepage_url, hidden, created_at) VALUES
    (1, 'Alice Studio',     'https://fantia.example/alice',  false, now() - interval '300 days'),
    (2, 'Bob Circle',       'https://bob-circle.example',    false, now() - interval '250 days'),
    (3, 'Carol Works',      'https://patreon.example/carol', false, now() - interval '200 days'),
    (4, 'Dan Circle',       'https://dan-circle.example',    true,  now() - interval '150 days'),
    (5, 'No Account Studio', NULL,                           false, now() - interval '100 days'),
    (6, 'Empty Studio',      'https://empty-studio.example',  false, now() - interval '50 days'); -- 名下一个媒体都没有

INSERT INTO media_creator_platform (media_creator_id, platform, platform_author_id, url) VALUES
    (1, 'fantia',  '1001', 'https://fantia.example/fanclubs/1001'),
    (2, 'fanbox',  '2002', 'https://2002.fanbox.example/'),
    (3, 'patreon', '3003', 'https://patreon.example/carol'),  -- 和 homepage_url 一致：主推的就是平台主页
    (4, 'fantia',  '1004', 'https://fantia.example/fanclubs/1004');

INSERT INTO media_creator_alias (media_creator_id, alias, language, source) VALUES
    (1, 'アリススタジオ', 'ja', 'crawler'),
    (2, 'bob-circle',     'en', 'manual');

-- ── 脚本创作者 ────────────────────────────────────────────────
INSERT INTO script_creator (id, name, homepage_url, hidden, created_at) VALUES
    (1, 'Dave Scripts',    'https://dave-scripts.example',    false, now() - interval '280 days'),
    (2, 'Erin',            'https://patreon.example/erin',    false, now() - interval '260 days'),
    (3, 'Frank',           NULL,                              false, now() - interval '240 days'),
    (4, 'Grace',           'https://grace.example',           false, now() - interval '220 days'),
    (5, 'Hidden Scripter', 'https://hidden-scripter.example', true,  now() - interval '200 days'),
    (6, 'New Scripter',    NULL,                              false, now() - interval '50 days'); -- 名下一个脚本都没有

INSERT INTO script_creator_platform (script_creator_id, platform, platform_author_id, url) VALUES
    (1, 'fantia',  '4001', 'https://fantia.example/fanclubs/4001'),
    (1, 'fanbox',  '4002', 'https://dave.fanbox.example/'),   -- vanity 名和 id 对不上：URL 推不出来的实例
    (2, 'patreon', '5005', 'https://patreon.example/erin'),
    (4, 'fanbox',  '5006', NULL),                             -- 边界：只有 id，主页还没抓到
    (5, 'fantia',  '5007', 'https://fantia.example/fanclubs/5007');

INSERT INTO script_creator_alias (script_creator_id, alias, language, source) VALUES
    (1, 'DaveScripts', 'en', 'crawler'),
    (1, 'デイブ',      'ja', 'manual');

-- ── 媒体 1–12：手写的边界情况 ─────────────────────────────────
INSERT INTO media (id, media_creator_id, title, media_type, thumbnail_key, hidden, created_at) VALUES
    (1,  1, 'SSIS-001 Sample Title',  'video', 'thumbs/ssis-001.jpg',      false, now() - interval '10 days'),
    (2,  1, 'Two Authors Work',       'video', 'thumbs/two-authors.jpg',   false, now() - interval '9 days'),
    (3,  2, 'Two Platforms Work',     'video', 'thumbs/two-platforms.jpg', false, now() - interval '8 days 20 hours'),
    (4,  2, 'Compilation Part A',     'video', 'thumbs/compilation-a.jpg', false, now() - interval '8 days 10 hours'),
    (5,  2, 'Compilation Part B',     'video', 'thumbs/compilation-b.jpg', false, now() - interval '8 days'),
    (6,  3, 'No Thumbnail Work',      'video', NULL,                       false, now() - interval '7 days'),
    (7,  3, 'Audio Work ASMR',        'audio', 'thumbs/audio-work.jpg',    false, now() - interval '6 days'),
    (8,  3, 'Hidden Work',            'video', 'thumbs/hidden-work.jpg',   true,  now() - interval '5 days'),
    (9,  1, 'Work With Hidden Unit',  'video', 'thumbs/hidden-unit.jpg',   false, now() - interval '4 days'),
    (10, 4, 'Work By Hidden Creator', 'video', 'thumbs/hidden-creator.jpg', false, now() - interval '3 days'),
    (11, 5, 'Work Without Scripts',   'video', 'thumbs/no-scripts.jpg',    false, now() - interval '2 days'),
    (12, 5, '日本語タイトルの作品',    'video', 'thumbs/nihongo.jpg',       false, now() - interval '1 day');

INSERT INTO media_tag (media_id, tag_id) VALUES
    (1, 1), (1, 6),
    (2, 2),
    (4, 4), (5, 4),
    (7, 3), (7, 7), (7, 8),
    (12, 7);

-- tag 的多语言（D25）：翻译是 manual 别名，别的写法是 crawler 别名。
-- 展示按当前 URL 语言取，取不到回退 name 原文（1、2 就是无别名的回退边界）。
INSERT INTO tag_alias (tag_id, alias, language, source) VALUES
    (3, '音声',          'ja', 'manual'),
    (4, '総集編',        'ja', 'crawler'),
    (7, '日本語',        'ja', 'manual'),
    (8, 'Ear Cleaning', 'en', 'manual');

-- affiliate_url（D57）：带推广参数的完整地址，没回填就是 NULL。media 1 的两条回填了
INSERT INTO media_download (media_id, platform, url, affiliate_url) VALUES
    (1, 'store_a', 'https://store-a.example/items/SSIS-001', 'https://store-a.example/items/SSIS-001?via=uwuverse'),
    (1, 'store_b', 'https://store-b.example/v/10001',        'https://store-b.example/v/10001?via=uwuverse'),
    (2, 'store_a', 'https://store-a.example/items/two-authors', NULL),
    (3, 'store_a', 'https://store-a.example/items/two-platforms', NULL),
    (6, 'store_b', 'https://store-b.example/v/10006',        NULL);

-- 别名表里归一后相同的只能留一条，所以 ssis001 和它的全角写法只收了前一条
INSERT INTO media_alias (media_id, alias, language, source) VALUES
    (1,  'ssis001',            'en', 'crawler'),
    (1,  'サンプルタイトル',    'ja', 'manual'),
    (12, 'Nihongo Title Work', 'en', 'manual'),
    (12, '日本語タイトル',      'ja', 'crawler');

-- ── 脚本种类（D56）：站点定的清单，新种类加在末尾 ──────────────
INSERT INTO script_kind (code, position) VALUES
    ('L0',  1),  -- funscript
    ('CYC', 2),  -- Vorze 旋转
    ('PST', 3);  -- Vorze 活塞

-- ── 脚本单元 1–12 和它们的 post ────────────────────────────────
INSERT INTO script_unit (id, script_creator_id, media_id, hidden, created_at) VALUES
    (1,  1, 1,  false, now() - interval '9 days 12 hours'),
    (2,  1, 2,  false, now() - interval '8 days 12 hours'), -- 媒体 2，Dave 的单元
    (3,  2, 2,  false, now() - interval '8 days 6 hours'),  -- 媒体 2，Erin 的单元
    (4,  1, 3,  false, now() - interval '7 days 12 hours'),
    (5,  2, 4,  false, now() - interval '6 days 12 hours'),
    (6,  2, 5,  false, now() - interval '6 days 6 hours'),
    (7,  1, 6,  false, now() - interval '5 days 12 hours'),
    (8,  2, 7,  false, now() - interval '4 days 12 hours'),
    (9,  4, 9,  false, now() - interval '3 days 12 hours'),
    (10, 3, 9,  true,  now() - interval '3 days 6 hours'),  -- 隐藏的单元
    (11, 5, 10, false, now() - interval '2 days 12 hours'), -- 作者是隐藏的
    (12, 1, 12, false, now() - interval '12 hours');

-- is_paid（D55）：true 是付费，false 是免费。post 6 和 7 是同一条合集帖，在两个单元下各有一行
INSERT INTO post (id, script_unit_id, url, platform, is_paid, platform_post_id, published_at) VALUES
    (1,  1,  'https://fantia.example/posts/60001',  'fantia',  false, '60001', now() - interval '9 days 13 hours'),
    (2,  2,  'https://fantia.example/posts/60002',  'fantia',  true,  '60002', now() - interval '8 days 13 hours'),
    (3,  3,  'https://patreon.example/posts/60003', 'patreon', true,  '60003', now() - interval '8 days 7 hours'),
    (4,  4,  'https://fantia.example/posts/60004',  'fantia',  true,  '60004', now() - interval '7 days 13 hours'),
    (5,  4,  'https://fanbox.example/posts/60005',  'fanbox',  false, '60005', now() - interval '6 days 13 hours'),
    (6,  5,  'https://fanbox.example/posts/60006',  'fanbox',  true,  '60006', now() - interval '6 days 13 hours'),
    (7,  6,  'https://fanbox.example/posts/60006',  'fanbox',  true,  '60006', now() - interval '6 days 13 hours'),
    (8,  7,  'https://fantia.example/posts/60008',  'fantia',  false, '60008', now() - interval '5 days 13 hours'),
    (9,  8,  'https://patreon.example/posts/60009', 'patreon', true,  '60009', now() - interval '4 days 13 hours'),
    (10, 9,  'https://fanbox.example/posts/60010',  'fanbox',  false, '60010', now() - interval '3 days 13 hours'),
    (11, 10, 'https://fantia.example/posts/60011',  'fantia',  false, '60011', now() - interval '3 days 7 hours'),
    (12, 11, 'https://fantia.example/posts/60012',  'fantia',  false, '60012', now() - interval '2 days 13 hours'),
    (13, 12, 'https://fantia.example/posts/60013',  'fantia',  false, NULL,    NULL);

INSERT INTO script_unit_kind (script_unit_id, kind) VALUES
    (1,  'L0'), (1,  'CYC'), (1,  'PST'),
    (2,  'L0'), (2,  'PST'),
    (3,  'L0'),
    (4,  'L0'), (4,  'CYC'), (4,  'PST'),
    (5,  'L0'), (5,  'PST'),
    (6,  'L0'), (6,  'PST'),
    (8,  'L0'),
    (9,  'L0'), (9,  'PST'),
    (10, 'L0'), (10, 'CYC'), (10, 'PST'),
    (11, 'L0'),
    (12, 'L0'), (12, 'CYC'), (12, 'PST');

-- ── 媒体 13–112：批量生成的，用来撑翻页 ───────────────────────
-- 13–72 归 Alice，73–92 归 Bob，93–112 归 Carol。每 7 个有一个音频，每 10 个缺一张缩略图
INSERT INTO media (id, media_creator_id, title, media_type, thumbnail_key, hidden, created_at)
SELECT
    i,
    CASE WHEN i <= 72 THEN 1 WHEN i <= 92 THEN 2 ELSE 3 END,
    'Sample Work ' || lpad(i::text, 3, '0'),
    CASE WHEN i % 7 = 0 THEN 'audio' ELSE 'video' END,
    CASE WHEN i % 10 = 0 THEN NULL ELSE 'thumbs/sample-' || lpad(i::text, 3, '0') || '.jpg' END,
    false,
    now() - i * interval '1 hour'
FROM generate_series(13, 112) AS i;

INSERT INTO media_tag (media_id, tag_id)
SELECT i, (i % 7) + 1 FROM generate_series(13, 112) AS i
UNION
SELECT i, 4 FROM generate_series(15, 112, 5) AS i;

-- 每第 10 个回填了推广地址，一页里两种都有
INSERT INTO media_download (media_id, platform, url, affiliate_url)
SELECT
    i,
    'store_a',
    'https://store-a.example/items/sample-' || lpad(i::text, 3, '0'),
    CASE WHEN i % 10 = 0
         THEN 'https://store-a.example/items/sample-' || lpad(i::text, 3, '0') || '?via=uwuverse'
    END
FROM generate_series(13, 112) AS i;

-- Dave 给 Alice 的 60 个媒体各做了一个单元
INSERT INTO script_unit (id, script_creator_id, media_id, hidden, created_at)
SELECT i, 1, i, false, now() - i * interval '1 hour' + interval '30 minutes'
FROM generate_series(13, 72) AS i;

-- Erin 和 Frank 轮流给 Bob、Carol 的 40 个媒体做单元
INSERT INTO script_unit (id, script_creator_id, media_id, hidden, created_at)
SELECT 100 + (i - 73) / 2 + 1, 2, i, false, now() - i * interval '1 hour' + interval '30 minutes'
FROM generate_series(73, 111, 2) AS i;

INSERT INTO script_unit (id, script_creator_id, media_id, hidden, created_at)
SELECT 200 + (i - 74) / 2 + 1, 3, i, false, now() - i * interval '1 hour' + interval '30 minutes'
FROM generate_series(74, 112, 2) AS i;

-- Grace 也给其中 6 个做了
INSERT INTO script_unit (id, script_creator_id, media_id, hidden, created_at)
SELECT 300 + (i - 3) / 10, 4, i, false, now() - i * interval '1 hour' + interval '45 minutes'
FROM generate_series(13, 63, 10) AS i;

-- 批量单元每条一个 post，每 3 条有一个免费
INSERT INTO post (id, script_unit_id, url, platform, is_paid, platform_post_id, published_at)
SELECT
    1000 + u.id,
    u.id,
    'https://fantia.example/posts/' || (20000 + u.id),
    'fantia',
    u.id % 3 <> 0,
    (20000 + u.id)::text,
    u.created_at - interval '1 day'
FROM script_unit AS u
WHERE u.id >= 13;

-- 批量单元的脚本种类，每 3 个轮一轮：三种全有 / 只有 L0 / 没有
INSERT INTO script_unit_kind (script_unit_id, kind)
SELECT u.id, k.code
FROM script_unit AS u
CROSS JOIN (VALUES ('L0', 1), ('CYC', 2), ('PST', 3)) AS k (code, position)
WHERE u.id >= 13
  AND k.position <= CASE u.id % 3 WHEN 0 THEN 3 WHEN 1 THEN 1 ELSE 0 END;

-- id 是写死插进去的，序列还停在 0，拨到各自的最后一行，后面的正常写入才不会撞 id
SELECT
    setval(pg_get_serial_sequence('media_creator', 'id'),          (SELECT max(id) FROM media_creator)),
    setval(pg_get_serial_sequence('script_creator', 'id'),         (SELECT max(id) FROM script_creator)),
    setval(pg_get_serial_sequence('tag', 'id'),                    (SELECT max(id) FROM tag)),
    setval(pg_get_serial_sequence('media', 'id'),                  (SELECT max(id) FROM media)),
    setval(pg_get_serial_sequence('script_unit', 'id'),            (SELECT max(id) FROM script_unit)),
    setval(pg_get_serial_sequence('post', 'id'),                   (SELECT max(id) FROM post)),
    setval(pg_get_serial_sequence('media_creator_alias', 'id'),    (SELECT max(id) FROM media_creator_alias)),
    setval(pg_get_serial_sequence('media_alias', 'id'),            (SELECT max(id) FROM media_alias)),
    setval(pg_get_serial_sequence('script_creator_alias', 'id'),   (SELECT max(id) FROM script_creator_alias));
