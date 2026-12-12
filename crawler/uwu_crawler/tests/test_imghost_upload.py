
import io
import json
import urllib.error

import pytest

from uwu_crawler.imghost_upload import (ImghostUploadError, _multipart,
                                        upload_cover_webp)

_KEY = "ab/" + "c" * 64 + ".webp"


class _FakeResp:
  def __init__(self, payload: bytes):
    self.payload = payload

  def read(self) -> bytes:
    return self.payload

  def __enter__(self):
    return self

  def __exit__(self, *exc):
    return False


def test_multipart_builds_parseable_form():
  """手拼 multipart：file 字段带 WebP 内容头，可选字段空着不带"""
  data = b"\x01\x02webpbytes"
  boundary, body = _multipart(data, {"source_url": "https://img.example/x.jpg",
                                     "uploaded_by": "crawler",
                                     "source_url_empty": ""})
  assert boundary.encode() not in data   # 边界不与内容撞车（uuid hex vs 任意字节，这里只验形态）
  assert b'name="source_url"' in body
  assert b"name=\"source_url_empty\"" not in body   # 空字段不进表单
  file_part = body.split(b'name="file"; filename="cover.webp"')[1]
  assert b"Content-Type: image/webp" in file_part
  assert data in file_part
  assert body.endswith(f"--{boundary}--\r\n".encode())


def test_upload_success_returns_key(monkeypatch):
  """200 + {"key"} -> 返回 key；Bearer 令牌和 multipart 字段真的发出去"""
  captured = {}

  def fake_urlopen(req, timeout=None):
    captured["req"] = req
    return _FakeResp(json.dumps({"key": _KEY}).encode())

  monkeypatch.setattr("uwu_crawler.imghost_upload.urllib.request.urlopen", fake_urlopen)
  key = upload_cover_webp(b"webpbytes", source_url="https://img.example/x.jpg",
                          base_url="http://127.0.0.1:8090/", token="t")
  assert key == _KEY
  req = captured["req"]
  assert req.full_url == "http://127.0.0.1:8090/upload"   # 尾斜杠被吃掉
  assert req.get_header("Authorization") == "Bearer t"
  assert b"name=\"source_url\"" in req.data
  assert b"https://img.example/x.jpg" in req.data


def test_upload_missing_token_fails_before_request(monkeypatch):
  """令牌缺失在发请求前就报错，不发空令牌的请求"""
  def fail_urlopen(req, timeout=None):
    raise AssertionError("没有令牌不该发请求")

  monkeypatch.setattr("uwu_crawler.imghost_upload.urllib.request.urlopen", fail_urlopen)
  with pytest.raises(ImghostUploadError, match="IMGHOST_TOKEN"):
    upload_cover_webp(b"x", base_url="http://127.0.0.1:8090", token="")


def test_upload_http_error_carries_status(monkeypatch):
  """图床拒收（415 超规等）-> ImghostUploadError 带 HTTP 状态码和 error 详情"""
  err = urllib.error.HTTPError("http://127.0.0.1:8090/upload", 415, "unsupported",
                               None, io.BytesIO(b'{"error": "not webp"}'))

  def fake_urlopen(req, timeout=None):
    raise err

  monkeypatch.setattr("uwu_crawler.imghost_upload.urllib.request.urlopen", fake_urlopen)
  with pytest.raises(ImghostUploadError) as ei:
    upload_cover_webp(b"x", base_url="http://127.0.0.1:8090", token="t")
  assert ei.value.status == 415
  assert "not webp" in str(ei.value)


def test_upload_unreachable(monkeypatch):
  """图床没起（连接拒绝）-> ImghostUploadError，status=0"""
  def fake_urlopen(req, timeout=None):
    raise urllib.error.URLError("Connection refused")

  monkeypatch.setattr("uwu_crawler.imghost_upload.urllib.request.urlopen", fake_urlopen)
  with pytest.raises(ImghostUploadError) as ei:
    upload_cover_webp(b"x", base_url="http://127.0.0.1:8090", token="t")
  assert ei.value.status == 0
