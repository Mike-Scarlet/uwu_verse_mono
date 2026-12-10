
import re

# 探查脚本（只读）第 3 轮：定位 post 标题元素与正文分块的真实类名。

import os, sys
sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
html = open(os.path.join(root, "data", "fantia", "posts", "4363318.html"), encoding="utf-8").read()

# headline 的全部出现位置
print("headline count:", html.count("UwU Player v0.6.3"))
for m in re.finditer(r"UwU Player v0\.6\.3", html):
    s = max(0, m.start() - 250)
    ctx = re.sub(r"\s+", " ", html[s:m.end() + 30])
    print("---", ctx[-260:])

# 常见内容块类名候选
for pat in ["post-title", "content-block", "post-main", "postDetail", "post_content",
            "fanclub-post", "block-block", "post-contents", "free-content", "body"]:
    hits = sorted(set(re.findall(rf'class="([^"]*{pat}[^"]*)"', html)))
    if hits:
        print(f"{pat!r}:", hits[:6])

# <main> 区块的结构骨架：取 main 里前 60 个开标签的 id/class
i = html.find("<main")
if i >= 0:
    seg = html[i:i + 60000]
    tags = re.findall(r'<(div|section|h\d|article|p|ul|a)\b([^>]*)>', seg)[:80]
    for name, attrs in tags:
        cls = re.search(r'class="([^"]*)"', attrs)
        idm = re.search(r'id="([^"]*)"', attrs)
        print(f"<{name}> id={idm.group(1) if idm else '-'} class={(cls.group(1) if cls else '-')[:60]}")
