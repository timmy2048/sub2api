/* Camera-movement vocabulary for the studio prompt builder (Layer 1).
 * Sources: seedance-2.0 camera skill + cinematography-shot-language.md
 * (shot sizes, angles, movements, lens anchors, ending forms, banned
 * empty words), ai-film-skills R1-R14 craft rules, character-continuity
 * axis/eyeline rules, muse-video-prompt-skill cases (which movements have
 * Muse evidence). Adapted to Muse: plain camera language, no Seedance
 * syntax, no model IDs, no @ tags. The `banned` list and `cameraRules`
 * are data for the Layer 2 prompt lint; the builder only renders chips
 * from the five groups below. */

export interface StudioCameraVocabItem {
  zh: string
  en: string
  note: string
}

export interface StudioCameraVocabGroup {
  id: 'shotSizes' | 'angles' | 'movements' | 'lenses' | 'endings'
  items: StudioCameraVocabItem[]
}

export const studioCameraVocabulary: StudioCameraVocabGroup[] = [
  {
    id: 'shotSizes',
    items: [
    { zh: "极远景", en: "extreme wide shot", note: "交代规模、抵达、环境；人脸和文字会漂移，别要求面部表演" },
    { zh: "远景", en: "wide shot", note: "交代走位、舞蹈、运动或产品所处环境；动作保持简单可读" },
    { zh: "中远景", en: "medium wide shot", note: "人物全身带环境，适合入场、行走、空间关系" },
    { zh: "中景", en: "medium shot", note: "对话、产品使用、交接的默认景别，最稳妥" },
    { zh: "中近景", en: "medium close-up", note: "胸部以上，适合反应、讲解、半身产品展示" },
    { zh: "近景", en: "close-up", note: "情绪、质感、口播、产品细节；机位要稳、动作要小" },
    { zh: "特写", en: "extreme close-up", note: "眼睛、手部、局部细节；只拍一个信息点" },
    { zh: "微距", en: "macro shot", note: "材质、食物、珠宝、机械；避免大运镜和文字重绘" },
    ],
  },
  {
    id: 'angles',
    items: [
    { zh: "平视", en: "eye-level", note: "最自然的默认角度，不带情绪倾向" },
    { zh: "低角度", en: "low angle", note: "仰拍，显气势、体量、压迫感" },
    { zh: "高角度", en: "high angle", note: "俯视，显渺小、脆弱或全景交代" },
    { zh: "顶拍", en: "overhead shot", note: "正上方往下拍，适合桌面、地面构图" },
    { zh: "侧面", en: "profile shot", note: "人物或主体正侧面，适合行走、剪影、对视线" },
    { zh: "过肩", en: "over-the-shoulder shot", note: "越过一人肩膀看另一人，适合对话和主观代入" },
    { zh: "插入镜头", en: "insert shot", note: "手、道具、屏幕等局部插入，只交代一个细节" },
    { zh: "产品四分之三角度", en: "product three-quarter angle", note: "产品斜侧面，最能交代立体形态的角度" },
    ],
  },
  {
    id: 'movements',
    items: [
    { zh: "固定机位", en: "locked-off shot", note: "机位完全不动；口播、产品定格、文字、精细特效首选" },
    { zh: "缓慢推进", en: "slow push-in", note: "极缓地向主体靠近，适合发现、顿悟、情绪收拢" },
    { zh: "推近", en: "dolly-in", note: "向主体推进，适合揭示、亲密感、产品亮相" },
    { zh: "拉远", en: "pull-back", note: "从主体拉开，揭示环境、关系或结局" },
    { zh: "跟拍", en: "tracking shot", note: "镜头跟随主体移动，适合行走、追逐、产品运动" },
    { zh: "横移", en: "lateral track", note: "横向平移，适合队列、编舞、掠过前景层次" },
    { zh: "环绕", en: "orbit shot", note: "绕主体旋转，适合产品英雄镜头；主体须各角度都清晰" },
    { zh: "水平摇摄", en: "pan", note: "机位不动、镜头左右扫，适合扫视空间或跟随横向动作" },
    { zh: "上下摇摄", en: "tilt", note: "机位不动、镜头上下摇，适合从脚到头、从地面到天空" },
    { zh: "手持", en: "handheld camera", note: "轻微呼吸感晃动，适合真实感、紧张感；要主体时晃动须克制" },
    ],
  },
  {
    id: 'lenses',
    items: [
    { zh: "24mm 广角", en: "24mm wide lens", note: "空间张力大，适合环境、气势、夸张透视" },
    { zh: "35mm", en: "35mm lens", note: "接近人眼的自然街景视角，最通用的叙事焦段" },
    { zh: "50mm", en: "50mm lens", note: "轻微压缩感，适合人像、半身、日常质感" },
    { zh: "85mm", en: "85mm lens", note: "浅景深特写，适合面部情绪、产品细节" },
    { zh: "微距镜头", en: "macro lens", note: "拍材质细节专用，须配固定机位和小动作" },
    ],
  },
  {
    id: 'endings',
    items: [
    { zh: "圆满收尾", en: "ends with the action completed and motion settled", note: "动作做完、画面落定；独立成片、演示类首选" },
    { zh: "延续锚点", en: "ends with motion, gaze and camera still live for the next clip", note: "动作和镜头方向保持延续，下一条从此接上" },
    { zh: "循环接缝", en: "ends matching the opening frame for a seamless loop", note: "位置、动作相位、曝光须与开头一致，适合循环短片" },
    { zh: "主体定格", en: "ends holding the subject still and legible", note: "主体稳定清晰停够时间，适合产品、logo、包装" },
    { zh: "干净剪辑点", en: "ends on a clean cut point", note: "画面和声音落在清晰边界，适合当插入或替换镜头" },
    { zh: "高潮定格", en: "ends on the peak moment", note: "高潮故意落在最后一帧，适合笑点、惊吓、转场交接" },
    ],
  },
]

/* Empty phrases: they name no shot size, move, endpoint, or speed, so the
 * model cannot execute them. Kept for the Layer 2 lint; not rendered as
 * chips. */
export const studioCameraBannedWords: { en: string; reason: string }[] = [
    { en: "cinematic camera", reason: "空词：没说明景别、运镜、落点，模型无法执行" },
    { en: "dynamic shot", reason: "空词：没说明动什么、怎么动，等于没写" },
    { en: "epic zoom", reason: "空词：夸张副词加变焦，方向、速度、落点全无" },
    { en: "film look", reason: "空词：风格标签不是镜头语言，无法落到画面" },
    { en: "Hollywood style", reason: "空词：风格标签，替代不了具体的景别和运镜" },
    { en: "beautiful composition", reason: "空词：审美判断，没有可执行的构图信息" },
    { en: "dramatic cinematic zoom", reason: "空词：情绪词加变焦的叠加，仍无落点和速度" },
    { en: "shaky chaotic camera", reason: "空词：晃动失控会毁掉主体，须写明晃动幅度与跟随对象" },
]

/* One-line camera-field guidance (R2/R7/R9/R10/R11/R14 + eyeline-as-angle
 * + one-primary-move). Kept for the Layer 2 lint; the builder shows the
 * short guidance note instead (studio.builder.guidance). */
export const studioCameraRules: string[] = [
  "R2 只写动作不写结果：写“走向远处的门”，不写“越变越小”",
  "R7 镜头和光要具体指定、不赞美：写“低角度跟拍、向门口推进”，不写“动态镜头”",
  "R9 保持在动作轴线同一侧，别越轴：多人对话先定主角度，反打也不换边",
  "R10 镜头、景别、距离要成一套几何：焦段装不下两人就改景别，别堆形容词",
  "R11 速度要写在画面上：背景靠近、前景掠过一次、主体贴帧边，不写“爆发力”",
  "R14 结尾给一个定格状态：姿势落定、手放下、视线停住，保护剪辑点",
  "视线写角度：写“向左偏15度看向画外”，不写“看着对方”",
  "一条短片只用一个主运镜：写清起点、运镜、速度、落点；多运镜打架就拆成多条",
]
