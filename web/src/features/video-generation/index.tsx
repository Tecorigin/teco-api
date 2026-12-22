import { useQuery } from '@tanstack/react-query'
import {
  AlertCircle,
  ArrowUp,
  ArrowLeftRight,
  ChevronDown,
  Clock3,
  Copy,
  Download,
  History,
  FilePlus2,
  Film,
  Music2,
  Loader2,
  Play,
  SlidersHorizontal,
  Trash2,
  X,
} from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from '@/components/ui/collapsible'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ScrollArea } from '@/components/ui/scroll-area'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Switch } from '@/components/ui/switch'
import { Textarea } from '@/components/ui/textarea'
import { useVideoGenerationStore } from '@/stores/video-generation-store'

import {
  generateVideos,
  getUserModels,
  getVideoTask,
  isMiniMaxH3Model,
  uploadVideoReference,
} from './api'
import { TemporaryUpload } from './temporary-upload'
import type {
  VideoGenerationRequest,
  PersistedGeneratedVideo,
  VideoGenerationResponse,
  VideoGenerationTaskLogItem,
  ReferenceMediaKind,
} from './types'

type GeneratedVideo = PersistedGeneratedVideo

const MAX_VIDEO_WIDTH = 1280
const MAX_VIDEO_HEIGHT = 720
const H3_RESOLUTIONS = ['480P', '768P', '1080P'] as const
const H3_LORA_STEPS = 9
const MIN_INFERENCE_STEPS = 2
const H3_MAX_STEPS = 50
const REFERENCE_FORMATS = {
  jpg: ['image', 10, 'image/jpeg'],
  jpeg: ['image', 10, 'image/jpeg'],
  png: ['image', 10, 'image/png'],
  webp: ['image', 10, 'image/webp'],
  mp4: ['video', 50, 'video/mp4'],
  mov: ['video', 50, 'video/quicktime'],
  wav: ['audio', 15, 'audio/wav'],
  mp3: ['audio', 15, 'audio/mpeg'],
} as const

function readAudioReference(file: File, mimeType: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.addEventListener('load', () => {
      const data = String(reader.result)
      resolve(`data:${mimeType};base64,${data.slice(data.indexOf(',') + 1)}`)
    })
    reader.addEventListener('error', () => reject(reader.error))
    reader.addEventListener('abort', () =>
      reject(new Error('File read aborted'))
    )
    reader.readAsDataURL(file)
  })
}
const VIDEO_TASK_POLL_INTERVAL = 2000
const LEARNED_MODELS_STORAGE_KEY = 'video_generation_learned_models'
const VIDEO_MODEL_HINT_KEYWORDS = [
  'video',
  'wan',
  't2v',
  'kling',
  'sora',
  'veo',
  'hunyuan',
  'minimax',
]

function isLikelyVideoModel(modelName: string): boolean {
  const normalized = modelName.trim().toLowerCase()
  if (!normalized) return false
  return VIDEO_MODEL_HINT_KEYWORDS.some((keyword) =>
    normalized.includes(keyword)
  )
}

function ExpiredVideoPlaceholder({
  label,
  description,
}: {
  label: string
  description: string
}) {
  return (
    <div className='text-muted-foreground bg-muted/30 flex min-h-[280px] flex-col items-center justify-center gap-3 px-6 text-center'>
      <div className='bg-background/80 flex h-12 w-12 items-center justify-center rounded-full shadow-sm'>
        <AlertCircle className='h-6 w-6 text-amber-500' />
      </div>
      <div className='space-y-1'>
        <div className='text-foreground text-sm font-medium'>{label}</div>
        <div className='text-xs'>{description}</div>
      </div>
    </div>
  )
}

async function saveRemoteFile(url: string, filename: string) {
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  link.target = '_blank'
  link.rel = 'noopener noreferrer'
  document.body.appendChild(link)
  link.click()
  link.remove()
}

type ActiveVideoTask = {
  taskId: string
  model: string
  status: string
  progress: number
  createdAt?: number
}

function getTaskId(
  response?: VideoGenerationResponse | VideoGenerationTaskLogItem | null
) {
  return response?.task_id || (response?.id != null ? String(response.id) : '')
}

function getVideoUrlCandidate(
  item?: {
    url?: string
    download_url?: string
    result_url?: string
  } | null
) {
  return item?.url || item?.download_url || item?.result_url || ''
}

function getVideoBase64Url(base64?: string) {
  if (!base64) {
    return ''
  }

  try {
    const binary = atob(base64.replace(/^data:video\/[^;]+;base64,/, ''))
    const bytes = Uint8Array.from(binary, (character) =>
      character.charCodeAt(0)
    )
    return URL.createObjectURL(new Blob([bytes], { type: 'video/mp4' }))
  } catch {
    return ''
  }
}

function extractVideosFromResponse(
  response?: VideoGenerationResponse | VideoGenerationTaskLogItem | null,
  elapsed?: string
): GeneratedVideo[] {
  const videos: GeneratedVideo[] = []

  if (
    'data' in (response || {}) &&
    Array.isArray((response as VideoGenerationResponse)?.data)
  ) {
    for (const item of (response as VideoGenerationResponse).data) {
      const videoUrl = getVideoUrlCandidate(item)
      if (videoUrl) {
        videos.push({ src: videoUrl, elapsed })
        continue
      }

      const base64Url = getVideoBase64Url(item.b64_json)
      if (base64Url) {
        videos.push({ src: base64Url, elapsed, isBase64: true })
      }
    }
  }

  const topLevelUrl = getVideoUrlCandidate(response)
  if (topLevelUrl && !videos.some((item) => item.src === topLevelUrl)) {
    videos.push({ src: topLevelUrl, elapsed })
  }

  const taskResponse =
    response && 'result_url' in response
      ? (response as VideoGenerationTaskLogItem)
      : null
  const metadataUrl = getVideoUrlCandidate(taskResponse)
  if (metadataUrl && !videos.some((item) => item.src === metadataUrl)) {
    videos.push({ src: metadataUrl, elapsed })
  }

  return videos
}

function normalizeTaskStatus(status?: string) {
  return (status || 'queued').toLowerCase()
}

function parseTaskProgress(progress?: string | number) {
  if (typeof progress === 'number') {
    return Math.max(0, Math.min(100, progress))
  }

  const raw = String(progress || '')
    .trim()
    .replace(/%$/, '')
  const value = Number(raw)
  if (Number.isNaN(value)) {
    return 0
  }
  return Math.max(0, Math.min(100, value))
}

function isTaskCompleted(status?: string) {
  const normalized = normalizeTaskStatus(status)
  return normalized === 'completed' || normalized === 'success'
}

function isTaskFailed(status?: string) {
  const normalized = normalizeTaskStatus(status)
  return normalized === 'failed' || normalized === 'failure'
}

function appendHistoryRecord(
  request: VideoGenerationRequest,
  nextVideos: GeneratedVideo[]
) {
  useVideoGenerationStore.setState((state) => ({
    history: [
      {
        id: `${Date.now()}-${request.model}`,
        createdAt: Date.now(),
        request: { ...request, references: undefined, frames: undefined },
        videos: nextVideos,
      },
      ...state.history,
    ].slice(0, 20),
  }))
}

export function VideoGenerationPlayground() {
  const { t } = useTranslation()
  const { history, clearHistory } = useVideoGenerationStore()

  const [model, setModel] = useState('')
  const [prompt, setPrompt] = useState('')
  const [steps, setSteps] = useState(20)
  const [seed, setSeed] = useState(42)
  const [guidanceScale, setGuidanceScale] = useState(7.5)
  const [guidanceScale2, setGuidanceScale2] = useState(3.0)
  const [height, setHeight] = useState(160)
  const [width, setWidth] = useState(320)
  const [seconds, setSeconds] = useState(5)
  const [h3Seconds, setH3Seconds] = useState<number>()
  const [h3Resolution, setH3Resolution] =
    useState<(typeof H3_RESOLUTIONS)[number]>()
  const [h3Ratio, setH3Ratio] = useState<string>()
  const [h3Extra, setH3Extra] = useState({
    seed: '123',
    steps: String(H3_LORA_STEPS),
    flow_shift: '12',
    context_ir: true,
    lora: false,
  })
  const isH3 = isMiniMaxH3Model(model)
  const isBaseH3 = /^minimax-h3(?:-(?:ref2va|t2va))?$/i.test(model.trim())
  const h3MinimumSeconds = /^minimax-h3-max(?:-|$)/i.test(model) ? 5 : 4
  const minimumSeconds = isH3 ? h3MinimumSeconds : 1
  const requestedSeconds = isH3 ? (h3Seconds ?? (isBaseH3 ? 4 : 5)) : seconds
  const duration = Math.max(
    minimumSeconds,
    Math.min(isH3 ? 15 : Infinity, Math.floor(requestedSeconds || 1))
  )
  const [fps, setFps] = useState(16)
  const [showAllModels, setShowAllModels] = useState(false)
  const [learnedModels, setLearnedModels] = useState<string[]>([])
  const [isGenerating, setIsGenerating] = useState(false)
  const [videos, setVideos] = useState<GeneratedVideo[]>([])
  const [resultResolution, setResultResolution] = useState('')
  const [previewVideo, setPreviewVideo] = useState<GeneratedVideo | null>(null)
  const [pendingRequest, setPendingRequest] =
    useState<VideoGenerationRequest | null>(null)
  const [activeTask, setActiveTask] = useState<ActiveVideoTask | null>(null)
  const [generatedNotice, setGeneratedNotice] = useState<string | null>(null)
  const [showAdvancedSettings, setShowAdvancedSettings] = useState(false)
  const [mode, setMode] = useState<'reference' | 'frames' | 'edit' | 'extend'>(
    'reference'
  )
  const selectedMode = !isH3 && mode === 'frames' ? 'reference' : mode
  const frameMode = selectedMode === 'frames'
  const modeLabels = {
    reference: t('Omni reference'),
    frames: t('First and last frames'),
    edit: t('Video editing'),
    extend: t('Video extension'),
  }
  const [frames, setFrames] = useState<
    Partial<Record<'first' | 'last', { file: File; url: string }>>
  >({})
  const [framePreviews, setFramePreviews] = useState<
    Partial<Record<'first' | 'last', string>>
  >({})
  const frameInput = useRef<HTMLInputElement>(null)
  const frameSlot = useRef<'first' | 'last'>('first')
  const [referenceImages, setReferenceImages] = useState<
    {
      id: number
      file: File
      url: string
      kind: ReferenceMediaKind
    }[]
  >([])
  const [previewImages, setPreviewImages] = useState<string[]>([])
  const [referencePreview, setReferencePreview] = useState<{
    kind: ReferenceMediaKind
    label: string
    filename: string
    src: string
  } | null>(null)
  const [referencePreviewFailed, setReferencePreviewFailed] = useState(false)
  const [isUploadingImage, setIsUploadingImage] = useState(false)
  const imageInput = useRef<HTMLInputElement>(null)
  const nextImageId = useRef(0)
  const maxReferenceImages = 9
  const imageCount = referenceImages.filter(
    ({ kind }) => kind === 'image'
  ).length
  const tooManyReferenceImages = imageCount > maxReferenceImages
  const hasReferences = frameMode
    ? Boolean(frames.first || frames.last)
    : referenceImages.length > 0
  const h3Steps = h3Extra.lora
    ? H3_LORA_STEPS
    : Math.min(
        H3_MAX_STEPS,
        Math.max(
          MIN_INFERENCE_STEPS,
          Math.floor(Number(h3Extra.steps || H3_LORA_STEPS))
        )
      )
  const canUseAdaptiveRatio =
    hasReferences && !/^minimax-h3-(?:lite|nc)$/i.test(model.trim())
  const defaultH3Ratio = canUseAdaptiveRatio ? 'adaptive' : '16:9'
  const referenceRatio =
    h3Ratio && (h3Ratio !== 'adaptive' || canUseAdaptiveRatio)
      ? h3Ratio
      : defaultH3Ratio
  const ratio = frameMode ? 'adaptive' : referenceRatio
  const defaultH3Resolution = isBaseH3 && !hasReferences ? '480P' : '768P'
  const resolution = h3Resolution ?? defaultH3Resolution
  const flowShift = Number(h3Extra.flow_shift)
  const isFlowShiftValid = Number.isFinite(flowShift) && flowShift > 0

  useEffect(() => {
    const localURLs = referenceImages.map(({ file, kind }) =>
      kind === 'image' ? URL.createObjectURL(file) : ''
    )
    setPreviewImages(localURLs)
    return () =>
      localURLs.filter(Boolean).forEach((url) => URL.revokeObjectURL(url))
  }, [referenceImages])

  useEffect(() => {
    const first = frames.first && URL.createObjectURL(frames.first.file)
    const last = frames.last && URL.createObjectURL(frames.last.file)
    setFramePreviews({ first, last })
    return () => {
      if (first) URL.revokeObjectURL(first)
      if (last) URL.revokeObjectURL(last)
    }
  }, [frames])

  useEffect(() => {
    if (!referencePreview) return
    return () => URL.revokeObjectURL(referencePreview.src)
  }, [referencePreview])

  const handleUploadImages = async (files: File[], slot?: 'first' | 'last') => {
    if (!files.length || isUploadingImage || isGenerating) return
    const selected = files.flatMap((file) => {
      const extension = file.name.split('.').at(-1)?.toLowerCase() ?? ''
      const format = Object.hasOwn(REFERENCE_FORMATS, extension)
        ? REFERENCE_FORMATS[extension as keyof typeof REFERENCE_FORMATS]
        : undefined
      if (
        !format ||
        (slot && format[0] !== 'image') ||
        !file.size ||
        file.size > format[1] * 1024 * 1024
      ) {
        return []
      }
      return [{ file, kind: format[0], mimeType: format[2] }]
    })
    if (selected.length !== files.length) {
      toast.error(t('Reference file format or size is not supported'))
      return
    }
    const combined = slot ? selected : [...referenceImages, ...selected]
    if (
      combined.filter(({ kind }) => kind === 'image').length >
      maxReferenceImages
    ) {
      toast.error(
        t('Reference image limit: {{limit}}', { limit: maxReferenceImages })
      )
      return
    }
    if (
      ['video', 'audio'].some(
        (kind) => combined.filter((item) => item.kind === kind).length > 3
      )
    ) {
      toast.error(t('Up to 3 reference videos and 3 reference audio files'))
      return
    }
    setIsUploadingImage(true)
    try {
      const results = await Promise.allSettled(
        selected.map(async ({ file, kind, mimeType }) => {
          const id = nextImageId.current++
          const url =
            kind === 'audio'
              ? await readAudioReference(file, mimeType)
              : await uploadVideoReference(file, kind)
          return { id, file, kind, url }
        })
      )
      const uploaded = results.flatMap((result) =>
        result.status === 'fulfilled' ? [result.value] : []
      )
      if (slot) {
        const frame = uploaded[0]
        if (frame) setFrames((previous) => ({ ...previous, [slot]: frame }))
      } else {
        setReferenceImages((previous) => [...previous, ...uploaded])
      }
      if (uploaded.length < files.length) {
        toast.error(t('Reference file upload failed'))
      }
    } finally {
      setIsUploadingImage(false)
    }
  }

  const { data: models = [], isLoading: isLoadingModels } = useQuery({
    queryKey: ['video-generation-models', showAllModels],
    queryFn: () => getUserModels(showAllModels),
  })

  useEffect(() => {
    if (!activeTask?.taskId || !isGenerating) {
      return
    }

    let cancelled = false

    const pollTask = async () => {
      try {
        const response = await getVideoTask(activeTask.taskId)
        if (cancelled) return

        if (!response) {
          throw new Error(t('Failed to query video task status'))
        }

        const nextStatus = normalizeTaskStatus(response.status)
        const nextProgress = parseTaskProgress(response.progress)

        setActiveTask((current) =>
          current && current.taskId === activeTask.taskId
            ? {
                ...current,
                status: nextStatus,
                progress: nextProgress,
                createdAt: response.created_at ?? current.createdAt,
              }
            : current
        )

        if (isTaskFailed(nextStatus)) {
          setPendingRequest(null)
          setActiveTask(null)
          setIsGenerating(false)
          toast.error(response.fail_reason || t('Video generation failed'))
          return
        }

        if (isTaskCompleted(nextStatus)) {
          const nextVideos = extractVideosFromResponse(response)
          if (nextVideos.length === 0) {
            setPendingRequest(null)
            setActiveTask(null)
            setIsGenerating(false)
            toast.error(t('No videos were returned'))
            return
          }

          const request = pendingRequest
          if (request) {
            appendHistoryRecord(request, nextVideos)
          }

          setVideos(nextVideos)
          setGeneratedNotice(
            t(
              'Generated videos use temporary links. If they expire, they will no longer be displayed, so please save them as soon as possible.'
            )
          )
          setPendingRequest(null)
          setActiveTask(null)
          setIsGenerating(false)
          toast.success(t('Videos generated successfully'))
        }
      } catch (error: unknown) {
        if (cancelled) return
        const err = error as {
          response?: { data?: { message?: string } }
          message?: string
        }
        setPendingRequest(null)
        setActiveTask(null)
        setIsGenerating(false)
        toast.error(
          err?.response?.data?.message ||
            err?.message ||
            t('Failed to query video task status')
        )
      }
    }

    void pollTask()
    const timer = window.setInterval(() => {
      void pollTask()
    }, VIDEO_TASK_POLL_INTERVAL)

    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [activeTask?.taskId, isGenerating, pendingRequest, t])

  useEffect(() => {
    if (typeof window === 'undefined') return
    try {
      const raw = window.localStorage.getItem(LEARNED_MODELS_STORAGE_KEY)
      if (!raw) return
      const parsed = JSON.parse(raw) as unknown
      if (!Array.isArray(parsed)) return
      const sanitized = parsed
        .filter((item): item is string => typeof item === 'string')
        .map((item) => item.trim())
        .filter(Boolean)
      if (sanitized.length > 0) {
        setLearnedModels(Array.from(new Set(sanitized)))
      }
    } catch {
      // Ignore malformed local storage value.
    }
  }, [])

  const visibleModels = useMemo(() => {
    if (showAllModels) {
      return models
    }

    const learnedSet = new Set(learnedModels)
    const filtered = models.filter((option) => {
      if (learnedSet.has(option.value)) {
        return true
      }
      return isLikelyVideoModel(option.value)
    })

    if (model && !filtered.some((option) => option.value === model)) {
      const selected = models.find((option) => option.value === model)
      if (selected) {
        return [...filtered, selected]
      }
    }

    return filtered
  }, [learnedModels, model, models, showAllModels])

  useEffect(() => {
    if (visibleModels.length === 0) {
      if (model) {
        setModel('')
      }
      return
    }

    if (!model || !visibleModels.some((option) => option.value === model)) {
      setModel(visibleModels[0].value)
    }
  }, [model, visibleModels])

  const normalizedPayload: VideoGenerationRequest | null = useMemo(() => {
    if (!model || !prompt.trim() || (frameMode && !hasReferences)) {
      return null
    }

    return {
      model,
      prompt: prompt.trim(),
      ...(frameMode
        ? { frames: { first: frames.first?.url, last: frames.last?.url } }
        : {
            references: referenceImages.map(({ kind, url }) => ({ kind, url })),
          }),
      size: `${Math.min(MAX_VIDEO_WIDTH, Math.max(1, Math.floor(width)))}x${Math.min(MAX_VIDEO_HEIGHT, Math.max(1, Math.floor(height)))}`,
      seconds: duration,
      ...(isH3
        ? {
            h3Resolution: resolution,
            h3Ratio: ratio,
            extra: {
              seed: Math.floor(Number(h3Extra.seed || 123)),
              steps: h3Steps,
              flow_shift: flowShift,
              context_ir: h3Extra.context_ir,
              lora: h3Extra.lora,
            },
          }
        : {}),
      response_format: 'url',
      num_inference_steps: Math.max(MIN_INFERENCE_STEPS, Math.floor(steps)),
      seed: Math.floor(seed),
      guidance_scale: guidanceScale,
      guidance_scale_2: guidanceScale2,
      fps: Math.max(1, Math.floor(fps)),
    }
  }, [
    duration,
    flowShift,
    fps,
    frameMode,
    frames,
    hasReferences,
    guidanceScale,
    guidanceScale2,
    h3Extra,
    h3Steps,
    ratio,
    height,
    isH3,
    model,
    prompt,
    referenceImages,
    resolution,
    seed,
    steps,
    width,
  ])

  const handleGenerate = async () => {
    if (isUploadingImage || isGenerating || tooManyReferenceImages) {
      return
    }
    if (!model) {
      toast.error(t('Please select a model'))
      return
    }
    if (!prompt.trim()) {
      toast.error(t('Please enter a prompt'))
      return
    }
    if (isH3 && !isFlowShiftValid) {
      setShowAdvancedSettings(true)
      toast.error(`${t('Flow Shift')}: ${t('Please enter a valid number')}`)
      return
    }
    if (!normalizedPayload) {
      return
    }

    setIsGenerating(true)
    setVideos([])
    setResultResolution(
      normalizedPayload.h3Resolution ?? normalizedPayload.size
    )
    setGeneratedNotice(null)
    setPendingRequest(normalizedPayload)
    setActiveTask({
      taskId: '',
      model: normalizedPayload.model,
      status: 'submitting',
      progress: 0,
    })

    try {
      const requestPayload = normalizedPayload
      const response = await generateVideos(requestPayload)

      const nextVideos = extractVideosFromResponse(
        response,
        response.elapsed_time
      )
      const taskId = getTaskId(response)
      const normalizedStatus = normalizeTaskStatus(response.status)

      if (typeof window !== 'undefined') {
        setLearnedModels((prev) => {
          if (prev.includes(requestPayload.model)) {
            return prev
          }
          const next = [...prev, requestPayload.model]
          try {
            window.localStorage.setItem(
              LEARNED_MODELS_STORAGE_KEY,
              JSON.stringify(next)
            )
          } catch {
            // Ignore storage write failures.
          }
          return next
        })
      }

      if (nextVideos.length > 0) {
        setVideos(nextVideos)
        setGeneratedNotice(
          t(
            'Generated videos use temporary links. If they expire, they will no longer be displayed, so please save them as soon as possible.'
          )
        )
        appendHistoryRecord(requestPayload, nextVideos)
        setPendingRequest(null)
        setActiveTask(null)
        setIsGenerating(false)
        toast.success(t('Videos generated successfully'))
        return
      }

      if (taskId) {
        setActiveTask({
          taskId,
          model: response.model || requestPayload.model,
          status: normalizedStatus || 'queued',
          progress: parseTaskProgress(response.progress),
          createdAt: response.created_at,
        })
        toast.success(t('Video task submitted successfully'))
        return
      }

      if (isTaskFailed(normalizedStatus)) {
        setPendingRequest(null)
        setActiveTask(null)
        setIsGenerating(false)
        toast.error(response.error?.message || t('Video generation failed'))
        return
      }

      setPendingRequest(null)
      setActiveTask(null)
      setIsGenerating(false)
      toast.error(t('No videos were returned'))
    } catch (error: unknown) {
      const err = error as {
        response?: { data?: { message?: string } }
        message?: string
      }
      setPendingRequest(null)
      setActiveTask(null)
      setIsGenerating(false)
      toast.error(
        err?.response?.data?.message || err?.message || t('Generate failed')
      )
    }
  }

  const handleVideoLoadError = (targetVideo: GeneratedVideo) => {
    const markExpired = (list: GeneratedVideo[]) =>
      list.map((video) =>
        video.src === targetVideo.src ? { ...video, isExpired: true } : video
      )

    setVideos((current) => markExpired(current))
    useVideoGenerationStore.setState((state) => ({
      history: state.history.map((item) => ({
        ...item,
        videos: item.videos.map((video) =>
          video.src === targetVideo.src ? { ...video, isExpired: true } : video
        ),
      })),
    }))
    setPreviewVideo((current) =>
      current?.src === targetVideo.src
        ? { ...current, isExpired: true }
        : current
    )
  }

  const handleCopyVideoLink = async (video: GeneratedVideo) => {
    if (video.isExpired) {
      toast.error(t('Video expired'))
      return
    }
    try {
      await navigator.clipboard.writeText(video.src)
      toast.success(t('Video link copied'))
    } catch {
      toast.error(t('Copy failed'))
    }
  }

  const handleSaveVideo = async (video: GeneratedVideo, index: number) => {
    if (video.isExpired) {
      toast.error(t('Video expired'))
      return
    }
    try {
      await saveRemoteFile(video.src, `generated-video-${index + 1}.mp4`)
      toast.success(t('Video saved locally'))
    } catch {
      toast.error(t('Save failed'))
    }
  }

  const renderVideoGrid = (
    items: GeneratedVideo[],
    videoResolution: string
  ) => (
    <div className='grid grid-cols-1 gap-4 md:grid-cols-2'>
      {items.map((video, index) => (
        <div key={`${video.src}-${index}`} className='group space-y-2'>
          <button
            type='button'
            className='w-full text-left'
            onClick={() => !video.isExpired && setPreviewVideo(video)}
          >
            <div className='bg-background relative overflow-hidden rounded-md border'>
              {video.isExpired ? (
                <ExpiredVideoPlaceholder
                  label={t('Video expired')}
                  description={t('This temporary video link has expired.')}
                />
              ) : (
                <video
                  src={video.src}
                  className='h-auto max-h-[70vh] w-full object-contain'
                  muted
                  playsInline
                  preload='metadata'
                  onError={() => handleVideoLoadError(video)}
                />
              )}
              <div className='absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/60 to-transparent px-3 py-2 opacity-0 transition-opacity duration-200 group-hover:opacity-100'>
                <span className='text-xs text-white'>
                  {video.isExpired
                    ? t('Video expired')
                    : t('Click to preview video')}
                </span>
              </div>
              {!video.isExpired && (
                <div className='pointer-events-none absolute inset-0 flex items-center justify-center'>
                  <div className='flex h-12 w-12 items-center justify-center rounded-full bg-black/50 text-white'>
                    <Play className='ml-1 h-5 w-5 fill-current' />
                  </div>
                </div>
              )}
            </div>
          </button>
          <div className='text-muted-foreground flex items-center justify-between gap-3 text-xs'>
            <div className='space-y-1'>
              <span className='block'>
                {t('Video')} #{index + 1}
              </span>
              <div className='flex flex-wrap gap-x-3 gap-y-1'>
                <span>
                  {t('Resolution')}: {videoResolution}
                </span>
                <span>
                  {t('guidance_scale')}: {guidanceScale}
                </span>
                <span>
                  {t('guidance_scale_2')}: {guidanceScale2}
                </span>
              </div>
            </div>
            <div className='flex items-center gap-3'>
              {!video.isBase64 && <span>{t('Temporary video URL')}</span>}
              {video.elapsed && <span>{video.elapsed}</span>}
              {!video.isBase64 && (
                <Button
                  type='button'
                  variant='ghost'
                  size='icon'
                  className='h-7 w-7'
                  onClick={() => void handleCopyVideoLink(video)}
                  disabled={video.isExpired}
                >
                  <Copy className='h-4 w-4' />
                  <span className='sr-only'>{t('Copy video link')}</span>
                </Button>
              )}
              <Button
                type='button'
                variant='ghost'
                size='icon'
                className='h-7 w-7'
                onClick={() => void handleSaveVideo(video, index)}
                disabled={video.isExpired}
              >
                <Download className='h-4 w-4' />
                <span className='sr-only'>{t('Save video')}</span>
              </Button>
            </div>
          </div>
        </div>
      ))}
    </div>
  )

  return (
    <ScrollArea className='min-h-0 flex-1'>
      <div className='mx-auto flex w-full max-w-6xl flex-col gap-5 px-4 pb-6 md:px-6'>
        <section className='space-y-6 pb-4 md:space-y-9'>
          <div className='flex flex-wrap items-center justify-between gap-2 border-b py-3'>
            <Select
              value={model}
              onValueChange={(value) => setModel(value ?? '')}
            >
              <SelectTrigger
                aria-label={t('Model')}
                className='max-w-full border-transparent font-medium shadow-none sm:max-w-sm'
              >
                <SelectValue
                  placeholder={
                    isLoadingModels
                      ? t('Loading models...')
                      : t('Select a model')
                  }
                />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false}>
                {visibleModels.map((option) => (
                  <SelectItem key={option.value} value={option.value}>
                    {option.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <div className='flex flex-wrap items-center gap-3'>
              <Label className='text-muted-foreground flex items-center gap-2 text-xs'>
                <Switch
                  checked={showAllModels}
                  onCheckedChange={setShowAllModels}
                />
                {t('Show all models')}
              </Label>
              <TemporaryUpload />
            </div>
          </div>
          <h1 className='text-center text-2xl font-semibold'>
            {t('Video Generation')}
          </h1>
          <div className='border-primary/25 bg-card mx-auto w-full max-w-4xl rounded-lg border p-3 shadow-sm sm:p-4'>
            <div className='flex flex-wrap items-start gap-2'>
              {frameMode ? (
                <div className='flex shrink-0 items-center gap-1'>
                  <input
                    ref={frameInput}
                    type='file'
                    accept='.jpg,.jpeg,.png,.webp'
                    hidden
                    onChange={(event) => {
                      const file = event.currentTarget.files?.[0]
                      event.currentTarget.value = ''
                      if (file) {
                        void handleUploadImages([file], frameSlot.current)
                      }
                    }}
                  />
                  {(['first', 'last'] as const).map((slot) => {
                    const frame = frames[slot]
                    const label =
                      slot === 'first' ? t('First frame') : t('Last frame')
                    return (
                      <div key={slot} className='contents'>
                        {slot === 'last' && (
                          <Button
                            type='button'
                            variant='ghost'
                            size='icon-sm'
                            title={t('Swap frames')}
                            aria-label={t('Swap frames')}
                            disabled={
                              !hasReferences || isUploadingImage || isGenerating
                            }
                            onClick={() =>
                              setFrames(({ first, last }) => ({
                                first: last,
                                last: first,
                              }))
                            }
                          >
                            <ArrowLeftRight />
                          </Button>
                        )}
                        <div className='relative size-14'>
                          <Button
                            type='button'
                            variant='outline'
                            aria-label={label}
                            title={frame?.file.name ?? label}
                            className='bg-muted/45 size-full flex-col gap-1 border-dashed p-1 text-xs'
                            disabled={isUploadingImage || isGenerating}
                            onClick={() => {
                              if (frame) {
                                setReferencePreviewFailed(false)
                                setReferencePreview({
                                  kind: 'image',
                                  label,
                                  filename: frame.file.name,
                                  src: URL.createObjectURL(frame.file),
                                })
                              } else {
                                frameSlot.current = slot
                                frameInput.current?.click()
                              }
                            }}
                          >
                            {framePreviews[slot] ? (
                              <img
                                src={framePreviews[slot]}
                                alt=''
                                className='h-8 w-full object-contain'
                              />
                            ) : (
                              <FilePlus2 />
                            )}
                            <span className='max-w-full truncate'>{label}</span>
                          </Button>
                          {frame && (
                            <Button
                              type='button'
                              variant='secondary'
                              size='icon'
                              className='absolute -end-1 -top-1 size-6 rounded-full'
                              aria-label={`${t('Remove attachment')}: ${label}`}
                              disabled={isGenerating || isUploadingImage}
                              onClick={() =>
                                setFrames((previous) => ({
                                  ...previous,
                                  [slot]: undefined,
                                }))
                              }
                            >
                              <X />
                            </Button>
                          )}
                        </div>
                      </div>
                    )
                  })}
                </div>
              ) : (
                <>
                  <input
                    ref={imageInput}
                    type='file'
                    multiple
                    accept='.jpg,.jpeg,.png,.webp,.mp4,.mov,.wav,.mp3'
                    hidden
                    onChange={(event) => {
                      const files = [...(event.currentTarget.files ?? [])]
                      event.currentTarget.value = ''
                      void handleUploadImages(files)
                    }}
                  />
                  <div className='relative shrink-0'>
                    <Button
                      type='button'
                      variant='outline'
                      disabled={isUploadingImage || isGenerating}
                      aria-busy={isUploadingImage}
                      aria-label={t('Reference media')}
                      title={t('Reference media')}
                      onClick={() => imageInput.current?.click()}
                      className='bg-muted/45 h-14 min-w-18 flex-col gap-1 border-dashed px-2 py-1 text-xs'
                    >
                      {isUploadingImage && <Loader2 className='animate-spin' />}
                      {!isUploadingImage && (
                        <>
                          <FilePlus2 />
                          <span>{t('Reference media')}</span>
                        </>
                      )}
                    </Button>
                  </div>
                </>
              )}

              {!frameMode && referenceImages.length > 0 && (
                <div className='contents'>
                  {referenceImages.map((image, index) => {
                    const number = referenceImages
                      .slice(0, index + 1)
                      .filter(({ kind }) => kind === image.kind).length
                    const labels = {
                      image: t('Image'),
                      video: t('Video'),
                      audio: t('Audio'),
                    }
                    const label = `${labels[image.kind]} ${number}`
                    return (
                      <div
                        key={image.id}
                        className='bg-muted relative size-14 rounded-md'
                        title={`${label}: ${image.file.name}`}
                      >
                        <button
                          type='button'
                          className='focus-visible:ring-ring size-full cursor-pointer rounded-md focus-visible:ring-2 focus-visible:outline-none'
                          aria-label={`${t('Preview')}: ${label}`}
                          title={`${t('Preview')}: ${label}`}
                          onClick={() => {
                            setReferencePreviewFailed(false)
                            setReferencePreview({
                              kind: image.kind,
                              label,
                              filename: image.file.name,
                              src: URL.createObjectURL(image.file),
                            })
                          }}
                        >
                          {image.kind === 'image' && previewImages[index] && (
                            <span className='absolute inset-x-1 top-1 bottom-5'>
                              <img
                                src={previewImages[index]}
                                alt={label}
                                className='size-full object-contain'
                              />
                            </span>
                          )}
                          {image.kind !== 'image' && (
                            <div className='flex size-full items-center justify-center pb-3'>
                              {image.kind === 'video' ? (
                                <Film className='size-5' />
                              ) : (
                                <Music2 className='size-5' />
                              )}
                            </div>
                          )}
                          <span className='bg-background/90 absolute inset-x-1 bottom-1 truncate rounded px-1 text-center text-xs tabular-nums'>
                            {label}
                          </span>
                        </button>
                        <Button
                          type='button'
                          size='icon'
                          variant='secondary'
                          disabled={isUploadingImage || isGenerating}
                          aria-label={`${t('Remove attachment')}: ${label}`}
                          title={t('Remove attachment')}
                          onClick={() =>
                            setReferenceImages((previous) =>
                              previous.filter((item) => item !== image)
                            )
                          }
                          className='absolute -end-1 -top-1 size-6 rounded-full'
                        >
                          <X />
                        </Button>
                      </div>
                    )
                  })}
                </div>
              )}
            </div>
            {tooManyReferenceImages && (
              <p className='text-destructive mt-2 text-xs'>
                {t('Reference image limit: {{limit}}', {
                  limit: maxReferenceImages,
                })}
              </p>
            )}

            <Textarea
              aria-label={t('Prompt')}
              value={prompt}
              onChange={(e) => setPrompt(e.target.value)}
              placeholder={t('Text description of the desired video')}
              rows={3}
              className='mt-2 w-full min-w-0 resize-y border-0 bg-transparent px-0 shadow-none focus-visible:ring-0 dark:bg-transparent'
            />

            <Collapsible
              open={showAdvancedSettings}
              onOpenChange={setShowAdvancedSettings}
            >
              <div className='mt-2 flex items-center justify-between gap-2'>
                <div className='flex min-w-0 flex-wrap items-center gap-1'>
                  <Select
                    value={selectedMode}
                    onValueChange={(value) => {
                      if (
                        value === 'frames' ||
                        value === 'reference' ||
                        value === 'edit' ||
                        value === 'extend'
                      ) {
                        setMode(value)
                      }
                    }}
                    disabled={isGenerating || isUploadingImage}
                  >
                    <SelectTrigger
                      aria-label={t('Generation mode')}
                      className='h-8 max-w-full border-0 bg-transparent shadow-none'
                    >
                      <SelectValue>{modeLabels[selectedMode]}</SelectValue>
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value='reference'>
                        {modeLabels.reference}
                      </SelectItem>
                      <SelectItem value='frames' disabled={!isH3}>
                        {modeLabels.frames}
                      </SelectItem>
                      <SelectItem value='edit'>{modeLabels.edit}</SelectItem>
                      <SelectItem value='extend'>
                        {modeLabels.extend}
                      </SelectItem>
                    </SelectContent>
                  </Select>
                  <CollapsibleTrigger
                    render={<Button type='button' variant='ghost' size='sm' />}
                    aria-label={t('Advanced settings')}
                    title={t('Advanced settings')}
                  >
                    <SlidersHorizontal />
                    <span className='tabular-nums'>
                      {isH3 ? resolution : `${width}×${height}`} · {duration}s
                    </span>
                    <ChevronDown
                      className={`transition-transform ${showAdvancedSettings ? 'rotate-180' : ''}`}
                    />
                  </CollapsibleTrigger>
                </div>
                <Button
                  type='button'
                  size='icon'
                  className='shrink-0 rounded-full'
                  aria-label={t('Generate')}
                  title={t('Generate')}
                  onClick={handleGenerate}
                  disabled={
                    !normalizedPayload ||
                    tooManyReferenceImages ||
                    isGenerating ||
                    isLoadingModels ||
                    isUploadingImage
                  }
                >
                  {isGenerating ? (
                    <Loader2 className='animate-spin' />
                  ) : (
                    <ArrowUp />
                  )}
                </Button>
              </div>

              <CollapsibleContent className='mt-4 space-y-4'>
                {isH3 ? (
                  <div className='grid grid-cols-1 gap-4 sm:grid-cols-3'>
                    <Label className='flex-col items-start'>
                      {t('Resolution')}
                      <Select
                        value={resolution}
                        onValueChange={(value) =>
                          value && setH3Resolution(value)
                        }
                      >
                        <SelectTrigger>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {H3_RESOLUTIONS.map((option) => (
                            <SelectItem key={option} value={option}>
                              {option}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </Label>
                    <Label className='flex-col items-start'>
                      {t('Aspect Ratio')}
                      <Select
                        value={ratio}
                        disabled={frameMode}
                        onValueChange={(value) => value && setH3Ratio(value)}
                      >
                        <SelectTrigger>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {[
                            '16:9',
                            '9:16',
                            '21:9',
                            '4:3',
                            '3:4',
                            '1:1',
                            ...(canUseAdaptiveRatio || frameMode
                              ? ['adaptive']
                              : []),
                          ].map((option) => (
                            <SelectItem key={option} value={option}>
                              {option === 'adaptive' ? t('Auto') : option}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </Label>
                    <Label className='flex-col items-start'>
                      {t('seconds')}
                      <Input
                        type='number'
                        min={minimumSeconds}
                        max={15}
                        value={duration}
                        onChange={(event) =>
                          setH3Seconds(Number(event.target.value))
                        }
                      />
                    </Label>
                    {(
                      [
                        { key: 'seed', label: t('seed'), step: 1 },
                        {
                          key: 'steps',
                          label: t('num_inference_steps'),
                          step: 1,
                          min: MIN_INFERENCE_STEPS,
                          max: H3_MAX_STEPS,
                        },
                        {
                          key: 'flow_shift',
                          label: t('Flow Shift'),
                          step: 'any',
                        },
                      ] as const
                    ).map(({ key, label, step, ...limits }) => (
                      <Label key={key} className='flex-col items-start'>
                        {label}
                        <Input
                          type={key === 'flow_shift' ? 'text' : 'number'}
                          inputMode={
                            key === 'flow_shift' ? 'decimal' : undefined
                          }
                          step={key === 'flow_shift' ? undefined : step}
                          {...limits}
                          aria-invalid={
                            key === 'flow_shift' && !isFlowShiftValid
                          }
                          disabled={key === 'steps' && h3Extra.lora}
                          value={
                            key === 'steps' && h3Extra.lora
                              ? H3_LORA_STEPS
                              : h3Extra[key]
                          }
                          onBlur={
                            key === 'steps'
                              ? () =>
                                  setH3Extra((previous) => ({
                                    ...previous,
                                    steps: String(h3Steps),
                                  }))
                              : undefined
                          }
                          onChange={(event) => {
                            const value = event.target.value
                            if (
                              key === 'flow_shift' &&
                              !/^(?:(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d*)?|\.?)$/i.test(
                                value
                              )
                            ) {
                              return
                            }
                            setH3Extra((previous) => ({
                              ...previous,
                              [key]: value,
                            }))
                          }}
                        />
                      </Label>
                    ))}
                    {(
                      [
                        { key: 'context_ir', label: t('Context IR') },
                        { key: 'lora', label: t('LoRA') },
                      ] as const
                    ).map(({ key, label }) => (
                      <Label key={key} className='gap-3'>
                        <Switch
                          checked={h3Extra[key]}
                          onCheckedChange={(checked) =>
                            setH3Extra((previous) => ({
                              ...previous,
                              [key]: checked,
                            }))
                          }
                        />
                        {label}
                      </Label>
                    ))}
                  </div>
                ) : (
                  <>
                    <div className='grid grid-cols-1 gap-4 md:grid-cols-3'>
                      <div className='space-y-2'>
                        <Label>{t('num_inference_steps')}</Label>
                        <Input
                          type='number'
                          min={MIN_INFERENCE_STEPS}
                          value={steps}
                          onChange={(e) =>
                            setSteps(
                              Number(e.target.value || MIN_INFERENCE_STEPS)
                            )
                          }
                          onBlur={() =>
                            setSteps(
                              Math.max(MIN_INFERENCE_STEPS, Math.floor(steps))
                            )
                          }
                        />
                      </div>
                      <div className='space-y-2'>
                        <Label>{t('seed')}</Label>
                        <Input
                          type='number'
                          value={seed}
                          onChange={(e) => setSeed(Number(e.target.value || 0))}
                        />
                      </div>
                      <div className='space-y-2'>
                        <Label>{t('guidance_scale')}</Label>
                        <Input
                          type='number'
                          step='0.1'
                          value={guidanceScale}
                          onChange={(e) =>
                            setGuidanceScale(Number(e.target.value || 0))
                          }
                        />
                      </div>
                      <div className='space-y-2'>
                        <Label>{t('guidance_scale_2')}</Label>
                        <Input
                          type='number'
                          step='0.1'
                          value={guidanceScale2}
                          onChange={(e) =>
                            setGuidanceScale2(Number(e.target.value || 0))
                          }
                        />
                      </div>
                    </div>

                    <div className='grid grid-cols-1 gap-4 md:grid-cols-2'>
                      <div className='space-y-2'>
                        <Label>{t('seconds')}</Label>
                        <Input
                          type='number'
                          min={1}
                          value={seconds}
                          onChange={(e) =>
                            setSeconds(Number(e.target.value || 1))
                          }
                        />
                      </div>
                      <div className='space-y-2'>
                        <Label>{t('fps')}</Label>
                        <Input
                          type='number'
                          min={1}
                          value={fps}
                          onChange={(e) => setFps(Number(e.target.value || 1))}
                        />
                      </div>
                    </div>

                    <div className='grid grid-cols-1 gap-4 md:grid-cols-2'>
                      <div className='space-y-2'>
                        <Label>{t('Width')}</Label>
                        <Input
                          type='number'
                          min={1}
                          max={MAX_VIDEO_WIDTH}
                          value={width}
                          onChange={(e) =>
                            setWidth(
                              Math.min(
                                MAX_VIDEO_WIDTH,
                                Number(e.target.value || 1)
                              )
                            )
                          }
                        />
                      </div>
                      <div className='space-y-2'>
                        <Label>{t('Height')}</Label>
                        <Input
                          type='number'
                          min={1}
                          max={MAX_VIDEO_HEIGHT}
                          value={height}
                          onChange={(e) =>
                            setHeight(
                              Math.min(
                                MAX_VIDEO_HEIGHT,
                                Number(e.target.value || 1)
                              )
                            )
                          }
                        />
                      </div>
                    </div>
                  </>
                )}
              </CollapsibleContent>
            </Collapsible>
          </div>
        </section>

        <Card>
          <CardHeader>
            <CardTitle>{t('Generated videos')}</CardTitle>
          </CardHeader>
          <CardContent>
            {generatedNotice && (
              <p className='mb-4 text-sm text-amber-600'>{generatedNotice}</p>
            )}
            {isGenerating ? (
              <div className='bg-muted/20 flex min-h-[280px] flex-col items-center justify-center rounded-lg border border-dashed px-6 py-10 text-center'>
                <Loader2 className='text-primary h-8 w-8 animate-spin' />
                <p className='mt-4 text-sm font-medium'>
                  {t('Generating videos...')}
                </p>
                <p className='text-muted-foreground mt-2 text-sm'>
                  {t('Please wait while the model generates your videos.')}
                </p>
                {activeTask && (
                  <div className='mt-4 flex flex-col items-center gap-2 text-xs'>
                    <div className='text-muted-foreground flex items-center gap-2'>
                      <Clock3 className='h-3.5 w-3.5' />
                      <span>
                        {t('Task ID')}: {activeTask.taskId}
                      </span>
                      <span>
                        {t('Status')}: {activeTask.status}
                      </span>
                    </div>
                    <div className='bg-muted h-2 w-full max-w-sm overflow-hidden rounded-full'>
                      <div
                        className='bg-primary h-full transition-all'
                        style={{ width: `${activeTask.progress}%` }}
                      />
                    </div>
                    <p className='text-muted-foreground'>
                      {t('Progress')}: {activeTask.progress}%
                    </p>
                  </div>
                )}
                {pendingRequest && (
                  <div className='text-muted-foreground mt-4 flex items-center gap-2 text-xs'>
                    <Clock3 className='h-3.5 w-3.5' />
                    <span>
                      {t('Current task')}: {pendingRequest.model} ·{' '}
                      {pendingRequest.h3Resolution ?? pendingRequest.size}
                    </span>
                  </div>
                )}
              </div>
            ) : videos.length === 0 ? (
              <p className='text-muted-foreground text-sm'>
                {t('No videos yet. Enter a prompt and click generate.')}
              </p>
            ) : (
              renderVideoGrid(videos, resultResolution)
            )}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className='flex flex-row items-center justify-between gap-3'>
            <CardTitle className='flex items-center gap-2'>
              <History className='h-4 w-4' />
              {t('Generation history')}
            </CardTitle>
            <Button
              type='button'
              variant='outline'
              size='sm'
              onClick={clearHistory}
              disabled={history.length === 0}
            >
              <Trash2 className='mr-2 h-4 w-4' />
              {t('Clear history')}
            </Button>
          </CardHeader>
          <CardContent className='space-y-4'>
            {history.length === 0 ? (
              <p className='text-muted-foreground text-sm'>
                {t('No generation history yet.')}
              </p>
            ) : (
              history.map((item) => (
                <div key={item.id} className='space-y-3 rounded-lg border p-4'>
                  <div className='flex flex-col gap-2 md:flex-row md:items-center md:justify-between'>
                    <div className='space-y-1'>
                      <div className='text-sm font-medium'>
                        {item.request.model}
                      </div>
                      <div className='text-muted-foreground text-xs'>
                        {new Date(item.createdAt).toLocaleString()}
                      </div>
                    </div>
                    <div className='text-muted-foreground flex flex-wrap gap-x-3 gap-y-1 text-xs'>
                      <span>
                        {item.request.h3Resolution ?? item.request.size}
                      </span>
                      <span>
                        {t('guidance_scale')}: {item.request.guidance_scale}
                      </span>
                      <span>
                        {t('guidance_scale_2')}: {item.request.guidance_scale_2}
                      </span>
                      <span>
                        {t('seconds')}: {item.request.seconds}
                      </span>
                      <span>
                        {t('fps')}: {item.request.fps}
                      </span>
                    </div>
                  </div>
                  <p className='text-sm break-words'>{item.request.prompt}</p>
                  <p className='text-xs text-amber-600'>
                    {t(
                      'Some historical videos use temporary URLs and may expire.'
                    )}
                  </p>
                  {renderVideoGrid(
                    item.videos,
                    item.request.h3Resolution ?? item.request.size
                  )}
                </div>
              ))
            )}
          </CardContent>
        </Card>

        <Dialog
          open={Boolean(referencePreview)}
          onOpenChange={(open) => !open && setReferencePreview(null)}
        >
          <DialogContent className='max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-3xl'>
            <DialogHeader>
              <DialogTitle>
                {t('Preview')}: {referencePreview?.label}
              </DialogTitle>
            </DialogHeader>
            {referencePreview && (
              <div className='min-w-0 space-y-3'>
                <p className='text-muted-foreground text-sm break-all'>
                  {referencePreview.filename}
                </p>
                {referencePreviewFailed && (
                  <p role='alert' className='text-destructive text-sm'>
                    {t('Failed to load')}
                  </p>
                )}
                {!referencePreviewFailed &&
                  referencePreview.kind === 'image' && (
                    <img
                      src={referencePreview.src}
                      alt={referencePreview.label}
                      onError={() => setReferencePreviewFailed(true)}
                      className='mx-auto block h-auto max-h-[65dvh] w-auto max-w-full object-contain'
                    />
                  )}
                {!referencePreviewFailed &&
                  referencePreview.kind === 'video' && (
                    <video
                      src={referencePreview.src}
                      aria-label={referencePreview.label}
                      onError={() => setReferencePreviewFailed(true)}
                      controls
                      playsInline
                      preload='metadata'
                      className='max-h-[65dvh] w-full bg-black'
                    />
                  )}
                {!referencePreviewFailed &&
                  referencePreview.kind === 'audio' && (
                    <audio
                      src={referencePreview.src}
                      aria-label={referencePreview.label}
                      onError={() => setReferencePreviewFailed(true)}
                      controls
                      preload='metadata'
                      className='w-full'
                    />
                  )}
              </div>
            )}
          </DialogContent>
        </Dialog>

        <Dialog
          open={Boolean(previewVideo)}
          onOpenChange={(open) => !open && setPreviewVideo(null)}
        >
          <DialogContent className='w-[98vw] max-w-[1400px]'>
            <DialogHeader>
              <DialogTitle>{t('Video Preview')}</DialogTitle>
            </DialogHeader>
            {previewVideo && (
              <div className='space-y-4'>
                <div className='flex flex-wrap items-center justify-between gap-3'>
                  <div className='text-muted-foreground flex flex-wrap gap-x-4 gap-y-2 text-sm'>
                    <span>
                      {t('Resolution')}: {width}×{height}
                    </span>
                    <span>
                      {t('guidance_scale')}: {guidanceScale}
                    </span>
                    <span>
                      {t('guidance_scale_2')}: {guidanceScale2}
                    </span>
                    {previewVideo.elapsed && (
                      <span>
                        {t('Elapsed time')}: {previewVideo.elapsed}
                      </span>
                    )}
                  </div>
                  <div className='flex items-center gap-2'>
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      onClick={() => void handleCopyVideoLink(previewVideo)}
                      disabled={previewVideo.isExpired}
                    >
                      <Copy className='mr-2 h-4 w-4' />
                      {t('Copy video link')}
                    </Button>
                    <Button
                      type='button'
                      variant='outline'
                      size='sm'
                      onClick={() => void handleSaveVideo(previewVideo, 0)}
                      disabled={previewVideo.isExpired}
                    >
                      <Download className='mr-2 h-4 w-4' />
                      {t('Save video')}
                    </Button>
                  </div>
                </div>
                <div className='bg-muted/10 max-h-[80vh] overflow-auto rounded-md border'>
                  {previewVideo.isExpired ? (
                    <div className='min-h-[60vh]'>
                      <ExpiredVideoPlaceholder
                        label={t('Video expired')}
                        description={t(
                          'This temporary video link has expired.'
                        )}
                      />
                    </div>
                  ) : (
                    <video
                      src={previewVideo.src}
                      className='mx-auto block max-h-[80vh] w-full object-contain'
                      controls
                      autoPlay
                      playsInline
                      onError={() => handleVideoLoadError(previewVideo)}
                    />
                  )}
                </div>
              </div>
            )}
          </DialogContent>
        </Dialog>
      </div>
    </ScrollArea>
  )
}
