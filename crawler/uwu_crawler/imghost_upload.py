"""图床上传客户端（D54 第 3 步）：爬虫直连 POST {IMAGE_HOST_URL}/upload。

Bearer 令牌取 IMGHOST_TOKEN 环境变量——与图床服务读的是同一个变量，两边的令牌
天然一致；缺了在发请求前就报错。响应 {"key"} 以 imghost/ 实际代码为准：
key 由服务端按内容 SHA-256 算（形如 ab/cdef….webp），同内容同 key，重传天然幂等。
标准库 urllib + 手拼 multipart，不给爬虫拉 requests 这类新依赖。
"""

import json
import uuid
import urllib.error
import urllib.request

from config import IMAGE_HOST_URL, IMGHOST_TOKEN

_UPLOAD_PATH = "/upload"


class ImghostUploadError(Exception):
  """上传失败（令牌缺失 / 网络不通 / 图床拒收）：带 HTTP 状态码，0 = 没到 HTTP 层"""

  def __init__(self, message: str, status: int = 0):
    super().__init__(message)
    self.status = status


def upload_cover_webp(data: bytes, *, source_url: str = "",
                      base_url: str = "", token: str = "",
                      uploaded_by: str = "crawler",
                      timeout: float = 30.0) -> str:
  """成品字节 -> 图床，返回 key。非 200 或响应里没有 key 都抛 ImghostUploadError"""
  if not base_url:
    base_url = IMAGE_HOST_URL
  if not token:
    token = IMGHOST_TOKEN
  if not token:
    raise ImghostUploadError("IMGHOST_TOKEN 未设置（与图床服务共用同一个值）")

  boundary, body = _multipart(data, {
      "source_url": source_url,
      "uploaded_by": uploaded_by,
  })
  req = urllib.request.Request(
      base_url.rstrip("/") + _UPLOAD_PATH, data=body, method="POST",
      headers={
          "Authorization": f"Bearer {token}",
          "Content-Type": f"multipart/form-data; boundary={boundary}",
      })
  try:
    with urllib.request.urlopen(req, timeout=timeout) as resp:
      payload = json.loads(resp.read().decode("utf-8"))
  except urllib.error.HTTPError as e:
    detail = ""
    try:
      detail = json.loads(e.read().decode("utf-8")).get("error", "")
    except Exception:
      pass   # 错误体不是 JSON 时就带状态码本身
    raise ImghostUploadError(f"图床拒收（HTTP {e.code}）：{detail or e.reason}",
                             status=e.code) from e
  except urllib.error.URLError as e:
    raise ImghostUploadError(f"图床不可达：{e.reason}") from e
  except TimeoutError as e:
    raise ImghostUploadError("图床响应超时") from e

  key = payload.get("key") if isinstance(payload, dict) else None
  if not key:
    raise ImghostUploadError(f"图床响应里没有 key：{payload!r}")
  return key


def _multipart(data: bytes, fields: dict[str, str]) -> tuple[str, bytes]:
  """手拼 multipart/form-data：file 字段是主，其余普通字段。返回 (boundary, body)"""
  boundary = uuid.uuid4().hex
  parts: list[bytes] = []
  for name, value in fields.items():
    if not value:
      continue   # 可选字段空着就不带
    parts.append(
        f"--{boundary}\r\nContent-Disposition: form-data; name=\"{name}\"\r\n\r\n{value}\r\n"
        .encode("utf-8"))
  parts.append(
      f"--{boundary}\r\nContent-Disposition: form-data; name=\"file\"; "
      f"filename=\"cover.webp\"\r\nContent-Type: image/webp\r\n\r\n".encode("utf-8")
      + data + b"\r\n")
  parts.append(f"--{boundary}--\r\n".encode("utf-8"))
  return boundary, b"".join(parts)
