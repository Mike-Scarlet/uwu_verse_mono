

# 创作者级额外解析钩子：某些创作者的特定 post 需要专项解析（例如 287291 ミラ的
# 「タイムシート一覧表」索引帖，一个 post 里挂着全部作品的对照表），按 fanclub_id
# 注册在 HOOKS 里生效。parse_post.py 解析完基础结构后调 apply_creator_hooks；
# 钩子可以往 parsed dict 里加创作者自定义字段，或改写默认解析结果。
# MVP 只留缝，钩子等解析规则设计定了一起填。

HOOKS: dict[int, object] = {}


def apply_creator_hooks(fanclub_id: int, parsed: dict) -> dict:
  """命中 fanclub_id 的钩子就地改写 parsed；没注册的创作者原样返回"""
  hook = HOOKS.get(fanclub_id)
  if hook is not None:
    hook(parsed)
  return parsed
