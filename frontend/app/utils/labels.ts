import type { MediaType, ScriptKind } from '~/generated/api'

// 界面文字里按短码查的几组（D25：界面文字放前端，不进接口）。现在只有英文；
// 以后进翻译文件，动的是这个文件

const scriptKindLabels: Record<ScriptKind, string> = {
  L0: 'Funscript (L0)',
  CYC: 'Vorze rotation (CYC)',
  PST: 'Vorze piston (PST)',
}

// 脚本种类（D56）：站点定的清单，短码和播放器的轴短码是同一套
export function labelScriptKind(kind: ScriptKind): string {
  return scriptKindLabels[kind] ?? kind
}

const mediaTypeLabels: Record<MediaType, string> = {
  video: 'Video',
  audio: 'Audio',
}

export function labelMediaType(type: MediaType): string {
  return mediaTypeLabels[type] ?? type
}

// 平台名在库里是小写的标识（fantia、fanbox……）。认得的用正式写法，认不得的首字母大写
const platformLabels: Record<string, string> = {
  fantia: 'Fantia',
  fanbox: 'Fanbox',
  patreon: 'Patreon',
  dlsite: 'DLsite',
}

export function labelPlatform(platform: string): string {
  return platformLabels[platform] ?? platform.charAt(0).toUpperCase() + platform.slice(1)
}
