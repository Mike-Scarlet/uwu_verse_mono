"""封面成品 WebP 转换（D54 第 3 步，image-host.md §11.4）。

字节进字节出的纯逻辑：解码源图 -> 摆正 EXIF 方向 -> 等比缩到长边不超过 640
（只缩不放）-> WebP 编码，quality 从高往低试到体积不超过 512 KiB 为止。
EXIF / XMP / ICC 全不传参——Pillow 是显式传参才写进文件，不传就是干净的
（图床只验不加工，上传方负责做对）。

规格上限与图床 imgcheck 一致：宽高都 <=640、单张 <=512 KiB、格式 WebP。
max_side / max_bytes 做成参数只为单测能压出「怎么压都超限」的分支，调用方
别传，用默认值才和图床的验收对得上。
"""

import dataclasses
import io

from PIL import Image, ImageOps

MAX_SIDE = 640                 # 图床验收：任一边 <= 640
MAX_WEBP_BYTES = 512 * 1024    # 图床验收：单张 <= 512 KiB

# quality 从高往低试，步长 5，到 10 为止。图床同一画质下要的是小体积，
# method=6 是 WebP 压缩最慢但最好的档，70 张的量级无所谓慢
_QUALITY_LADDER = range(90, 5, -5)


class CoverError(Exception):
  """封面转换/自验失败基类：脚本按它分流计数，不挡整批"""


class CoverDecodeError(CoverError):
  """源图解不开（不是图 / 截断 / 超解压上限）：跳过该行，报告站长"""


class CoverTooLargeError(CoverError):
  """quality 试到底体积仍超上限：异常上报，不擅自再缩尺寸（规格只说缩到 640）"""


@dataclasses.dataclass
class CoverWebp:
  bytes: bytes   # 成品 WebP 字节
  width: int
  height: int
  quality: int   # 收敛命中的 quality，留档看画质水位


def _to_rgb_or_rgba(img: Image.Image) -> Image.Image:
  """统一成 WebP 认的两种模式：有透明通道的转 RGBA，其余转 RGB（CMYK/L/P 等）"""
  has_alpha = img.mode in ("RGBA", "LA", "PA") or (
      img.mode == "P" and "transparency" in img.info)
  if has_alpha:
    return img.convert("RGBA")
  if img.mode != "RGB":
    return img.convert("RGB")
  return img


def to_cover_webp(data: bytes, *, max_side: int = MAX_SIDE,
                  max_bytes: int = MAX_WEBP_BYTES) -> CoverWebp:
  """源图字节 -> 成品 WebP 字节。收敛不了抛 CoverTooLargeError，解不开抛 CoverDecodeError"""
  img, _ = _decode(data)
  img = _to_rgb_or_rgba(img)
  # 只缩不放：thumbnail 小于目标尺寸时保持原样；等比缩，长边到 max_side
  img.thumbnail((max_side, max_side), Image.Resampling.LANCZOS)

  for quality in _QUALITY_LADDER:
    buf = io.BytesIO()
    img.save(buf, "WEBP", quality=quality, method=6)   # 不传 exif/xmp/icc_profile -> 输出干净
    if buf.tell() <= max_bytes:
      return CoverWebp(bytes=buf.getvalue(), width=img.width, height=img.height,
                       quality=quality)
  raise CoverTooLargeError(
      f"quality 从 {_QUALITY_LADDER[0]} 压到 {_QUALITY_LADDER[-1]} 仍超 {max_bytes} 字节"
      f"（{img.width}x{img.height}）")


def verify_webp(data: bytes, *, max_side: int = MAX_SIDE,
                max_bytes: int = MAX_WEBP_BYTES) -> tuple[int, int]:
  """上传前自验（上传方负责做对）：能完整解码、是 WebP、尺寸体积都在规格内。
  返回 (width, height)。任一不过抛 CoverError 子类。"""
  if len(data) > max_bytes:
    raise CoverTooLargeError(f"成品 {len(data)} 字节超上限 {max_bytes}")
  img, fmt = _decode(data)
  if fmt != "WEBP":
    raise CoverDecodeError(f"成品不是 WebP（是 {fmt}）")
  if img.width > max_side or img.height > max_side:
    raise CoverTooLargeError(f"成品 {img.width}x{img.height} 超过 {max_side} 上限")
  return img.width, img.height


def _decode(data: bytes) -> tuple[Image.Image, str]:
  """完整解码（Pillow 默认惰性，这里强制 load 到底，半截文件在这步就炸）。
  返回 (图, 原格式名)；格式从摆正前的对象取——exif_transpose 返回的副本不带它"""
  try:
    img = Image.open(io.BytesIO(data))
    fmt = img.format
    img = ImageOps.exif_transpose(img)   # 摆正 EXIF 方向；顺带把整图 load 完
    img.load()
  except Exception as e:   # 边界函数：任意解码失败都归成一型，调用方只管跳过计数
    raise CoverDecodeError(f"源图解不开：{type(e).__name__}: {e}") from e
  return img, fmt or ""
