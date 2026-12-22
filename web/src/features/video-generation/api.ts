import { parseModelTags } from '@/features/models/lib/model-utils'
import { api } from '@/lib/api'

import type {
  ModelOption,
  VideoGenerationTaskQueryResponse,
  VideoGenerationRequest,
  VideoGenerationResponse,
} from './types'

// 获取全部模型的基础元数据（模型名、标签）。
// 使用轻量接口 /api/models/tags：一次返回全部模型（无分页限制），
// 且普通登录用户即可访问，不再依赖管理员权限的 /api/models/ 分页接口。
async function getAllModels() {
  const response = await api.get('/api/models/tags')
  const items = response.data?.data || []
  return items as Array<{ model_name: string; tags?: string }>
}

export async function getUserModels(
  includeAll = false
): Promise<ModelOption[]> {
  const [userModelsRes, modelsRes] = await Promise.all([
    api.get('/api/user/models'),
    includeAll ? Promise.resolve([]) : getAllModels(),
  ])

  const userModels = userModelsRes.data
  const modelItems = modelsRes

  if (!userModels.success || !Array.isArray(userModels.data)) {
    return []
  }

  if (includeAll) {
    return userModels.data.map((model: string) => ({
      label: model,
      value: model,
    }))
  }

  const videoModelSet = new Set(
    modelItems
      .filter((item) => parseModelTags(item.tags).includes('Video Generation'))
      .map((item) => item.model_name)
  )

  return userModels.data
    .filter((model: string) => videoModelSet.has(model))
    .map((model: string) => ({
      label: model,
      value: model,
    }))
}

export async function uploadVideoReference(
  file: File,
  kind: 'image' | 'video'
): Promise<string> {
  const form = new FormData()
  form.append('file', file)
  const response = await api.post<{
    success: boolean
    data?: { download_url: string }
  }>(`/api/video/reference-${kind}`, form, { skipErrorHandler: true })
  const url = response.data.data?.download_url
  if (!response.data.success || !url) throw new Error('Image upload failed')
  return url
}

export function isMiniMaxH3Model(model: string): boolean {
  return /^minimax-h3(?:-|$)/i.test(model.trim())
}

export async function generateVideos(
  payload: VideoGenerationRequest
): Promise<VideoGenerationResponse> {
  const isH3 = isMiniMaxH3Model(payload.model)
  const {
    references = [],
    frames,
    h3Resolution,
    h3Ratio,
    extra,
    ...request
  } = payload
  if (frames && (!isH3 || (!frames.first && !frames.last))) {
    throw new Error('Invalid MiniMax H3 frame request')
  }
  const images = references
    .filter(({ kind }) => kind === 'image')
    .map(({ url }) => url)
  const content = [
    { type: 'text', text: payload.prompt },
    ...(frames?.first
      ? [
          {
            type: 'image_url',
            image_url: { url: frames.first },
            role: 'first_frame',
          },
        ]
      : []),
    ...(frames?.last
      ? [
          {
            type: 'image_url',
            image_url: { url: frames.last },
            role: 'last_frame',
          },
        ]
      : []),
    ...(frames ? [] : references).map(({ kind, url }) => ({
      type: `${kind}_url`,
      [`${kind}_url`]: { url },
      role: `reference_${kind}`,
    })),
  ]
  const hasAudioOrVideo = images.length !== references.length
  const body = isH3
    ? {
        model: payload.model,
        duration: payload.seconds,
        resolution: h3Resolution,
        ratio: frames ? 'adaptive' : h3Ratio,
        extra,
        content,
      }
    : {
        ...request,
        ...(hasAudioOrVideo ? { content } : {}),
        ...(!hasAudioOrVideo && images.length === 1
          ? { image: images[0] }
          : {}),
        ...(!hasAudioOrVideo && images.length > 1 ? { images } : {}),
      }
  const res = await api.post(
    isH3 ? '/pg/videos/minimax' : '/pg/videos/generations',
    body,
    {
      skipErrorHandler: true,
    } as Record<string, unknown>
  )
  return res.data
}

export async function getVideoTask(taskId: string) {
  const res = await api.get('/api/task/self', {
    params: {
      task_id: taskId,
      p: 0,
      page_size: 1,
    },
    skipErrorHandler: true,
  } as Record<string, unknown>)

  const payload = res.data as VideoGenerationTaskQueryResponse
  return payload?.data?.items?.[0] ?? null
}
