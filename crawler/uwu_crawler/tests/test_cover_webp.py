
import io
import random

import pytest
from PIL import Image

from uwu_crawler import cover_webp
from uwu_crawler.cover_webp import (CoverDecodeError, CoverTooLargeError,
                                    to_cover_webp, verify_webp)


def _noise_jpeg(w, h) -> bytes:
  """现场合成噪声测试图（随机字节图片压不出体积，才测得出收敛逻辑）"""
  rnd = random.Random(w * 10000 + h)
  img = Image.frombytes("RGB", (w, h), rnd.randbytes(w * h * 3))
  buf = io.BytesIO()
  img.save(buf, "JPEG")
  return buf.getvalue()


def _webp_size(source: bytes, quality: int) -> int:
  """走模块同一条流水线，只看某档 quality 下的成品体积（测试用白盒辅助）"""
  img, _ = cover_webp._decode(source)
  img = cover_webp._to_rgb_or_rgba(img)
  img.thumbnail((640, 640), Image.Resampling.LANCZOS)
  buf = io.BytesIO()
  img.save(buf, "WEBP", quality=quality, method=6)
  return buf.tell()


def test_resize_and_aspect():
  """1600x1200 -> 长边收到 640，等比；容器是 WebP，体积在规格内"""
  out = to_cover_webp(_noise_jpeg(1600, 1200))
  assert out.width == 640 and out.height == 480
  assert out.bytes.startswith(b"RIFF")
  assert len(out.bytes) <= 512 * 1024


def test_no_upscale():
  """小图不放大（只缩不放）：200x100 保持原样"""
  out = to_cover_webp(_noise_jpeg(200, 100))
  assert (out.width, out.height) == (200, 100)


def test_exif_orientation_fixed_and_clean():
  """横拍方向标签（Orientation 6）被摆正（宽高互换），且输出不带 EXIF/XMP/ICC——
  Pillow 显式传参才写元数据，本模块全不传（图床只验不加工的前提）"""
  rnd = random.Random(3)
  img = Image.frombytes("RGB", (800, 400), rnd.randbytes(800 * 400 * 3))
  exif = Image.Exif()
  exif[274] = 6   # 0x0112 Orientation：显示时转 90°
  buf = io.BytesIO()
  img.save(buf, "JPEG", exif=exif)
  out = to_cover_webp(buf.getvalue())
  # 摆正后竖起来了（不摆正会出 640x320 的横图）；再经 640 缩放为 320x640
  assert (out.width, out.height) == (320, 640)
  reopened = Image.open(io.BytesIO(out.bytes))
  assert "exif" not in reopened.info and "xmp" not in reopened.info \
      and "icc_profile" not in reopened.info


def test_transparency_preserved():
  """RGBA 带透明 -> WebP 透明通道还在（P 模式带 transparency 同走 RGBA）"""
  rng = random.Random(7)
  img = Image.new("RGBA", (120, 90))
  img.putdata([(rng.randrange(256), rng.randrange(256), rng.randrange(256),
                0 if x % 2 else 255)
               for x in range(120) for _ in range(90)])
  buf = io.BytesIO()
  img.save(buf, "PNG")
  out = to_cover_webp(buf.getvalue())
  reopened = Image.open(io.BytesIO(out.bytes))
  assert reopened.mode == "RGBA" and reopened.width == 120


def test_garbage_raises_decode_error():
  """不是图 / 截断的输入 -> CoverDecodeError（明确异常类型，不裸抛）"""
  with pytest.raises(CoverDecodeError):
    to_cover_webp(b"this is not an image at all")
  real = _noise_jpeg(100, 80)
  with pytest.raises(CoverDecodeError):
    to_cover_webp(real[:64])   # 半截文件


def test_size_converges_by_quality_ladder(monkeypatch):
  """体积收敛：高档超限就往低试，试到能装下为止。
  上限取 q90 与 q10 体积的中间值，阶梯钉成 [90, 10]，断言命中的是低档——
  与具体图片压出多少字节无关，确定性成立靠的是「同图 q10 必小于 q90」"""
  monkeypatch.setattr(cover_webp, "_QUALITY_LADDER", [90, 10])
  source = _noise_jpeg(640, 640)
  s90, s10 = _webp_size(source, 90), _webp_size(source, 10)
  assert s10 < s90
  target = (s90 + s10) // 2
  out = to_cover_webp(source, max_bytes=target)
  assert len(out.bytes) <= target
  assert out.quality == 10   # q90 装不下，降到了 10


def test_incompressible_raises_too_large():
  """怎么压都超限 -> CoverTooLargeError（不擅自再缩尺寸，明确异常上报）"""
  with pytest.raises(CoverTooLargeError):
    to_cover_webp(_noise_jpeg(640, 640), max_bytes=64)   # 任何一档都装不下的上限


def test_verify_webp_roundtrip():
  """上传前自验：成品过验并回尺寸；非 WebP / 超尺寸 / 超体积被拦"""
  out = to_cover_webp(_noise_jpeg(300, 500))
  assert verify_webp(out.bytes) == (300, 500)

  png = io.BytesIO()
  Image.new("RGB", (10, 10)).save(png, "PNG")
  with pytest.raises(CoverDecodeError):
    verify_webp(png.getvalue())   # 不是 WebP

  with pytest.raises(CoverTooLargeError):
    verify_webp(out.bytes, max_side=100)   # 尺寸超假想上限

  with pytest.raises(CoverTooLargeError):
    verify_webp(out.bytes, max_bytes=32)   # 体积超假想上限
