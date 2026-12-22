/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { ColumnDef } from '@tanstack/react-table'
import { AlertCircle, Check, Copy, Download, FileText, Music, Play } from 'lucide-react'
/* eslint-disable react-refresh/only-export-components */
import { useState, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { StatusBadge } from '@/components/status-badge'
import { DataTableColumnHeader } from '@/components/data-table'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'
import { useCopyToClipboard } from '@/hooks/use-copy-to-clipboard'
import { getUserAvatarFallback, getUserAvatarStyle } from '@/lib/avatar'
import { formatTimestampToDate } from '@/lib/format'
import { cn } from '@/lib/utils'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'

import { TASK_ACTIONS, TASK_STATUS } from '../../constants'
import { taskActionMapper, taskStatusMapper } from '../../lib/mappers'
import type { TaskLog } from '../../types'
import {
  AudioPreviewDialog,
  type AudioClip,
} from '../dialogs/audio-preview-dialog'
import { FailReasonDialog } from '../dialogs/fail-reason-dialog'
import { useUsageLogsContext } from '../usage-logs-provider'
import {
  createDurationColumn,
  createChannelColumn,
  createProgressColumn,
} from './column-helpers'

function parseTaskData(data: unknown): unknown[] {
  if (Array.isArray(data)) return data
  if (typeof data === 'string') {
    try {
      const parsed = JSON.parse(data)
      return Array.isArray(parsed) ? parsed : []
    } catch {
      return []
    }
  }
  return []
}

function getVideoUrlFromValue(value: unknown): string {
  if (!value || typeof value !== 'object') return ''
  const record = value as Record<string, unknown>
  const direct = [record.result_url, record.url, record.download_url].find(
    (item) => typeof item === 'string' && item.trim()
  )
  if (typeof direct === 'string') return direct.trim()

  const metadata = record.metadata
  if (metadata && typeof metadata === 'object' && !Array.isArray(metadata)) {
    const metaRecord = metadata as Record<string, unknown>
    const metaUrl = [metaRecord.url, metaRecord.download_url].find(
      (item) => typeof item === 'string' && item.trim()
    )
    if (typeof metaUrl === 'string') return metaUrl.trim()
  }

  return ''
}

function getTaskVideoUrl(log: TaskLog): string {
  if (typeof log.result_url === 'string' && log.result_url.trim()) {
    return log.result_url.trim()
  }

  const data = parseTaskData(log.data)
  for (const item of data) {
    const url = getVideoUrlFromValue(item)
    if (url) return url
  }

  return getVideoUrlFromValue(log.data)
}

function parseTaskProperties(properties: unknown): Record<string, unknown> | null {
  if (!properties) return null
  if (typeof properties === 'object' && !Array.isArray(properties)) {
    return properties as Record<string, unknown>
  }
  if (typeof properties === 'string') {
    try {
      const parsed = JSON.parse(properties)
      if (parsed && typeof parsed === 'object' && !Array.isArray(parsed)) {
        return parsed as Record<string, unknown>
      }
    } catch {
      return null
    }
  }
  return null
}

function getOriginModelName(log: TaskLog): string {
  const properties = parseTaskProperties(log.properties)
  const modelName = properties?.origin_model_name
  return typeof modelName === 'string' ? modelName.trim() : ''
}

function AudioPreviewCell({ log }: { log: TaskLog }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const clips = useMemo(() => {
    const data = parseTaskData(log.data)
    return data.filter(
      (c) =>
        c && typeof c === 'object' && (c as Record<string, unknown>).audio_url
    )
  }, [log.data])

  if (clips.length === 0) return null

  return (
    <>
      <button
        type='button'
        className='group flex items-center gap-1 text-left text-xs'
        onClick={() => setOpen(true)}
      >
        <Music className='text-muted-foreground size-3' />
        <span className='text-foreground leading-snug group-hover:underline'>
          {t('Click to preview audio')}
        </span>
      </button>
      <AudioPreviewDialog
        open={open}
        onOpenChange={setOpen}
        clips={clips as AudioClip[]}
      />
    </>
  )
}

function ExpiredVideoPlaceholder({ label, description }: { label: string; description: string }) {
  return (
    <div className='text-muted-foreground flex min-h-[320px] flex-col items-center justify-center gap-3 bg-muted/30 px-6 text-center'>
      <div className='flex h-12 w-12 items-center justify-center rounded-full bg-background/80 shadow-sm'>
        <AlertCircle className='h-6 w-6 text-amber-500' />
      </div>
      <div className='space-y-1'>
        <div className='text-foreground text-sm font-medium'>{label}</div>
        <div className='text-xs'>{description}</div>
      </div>
    </div>
  )
}

function VideoPreviewCell({ log }: { log: TaskLog }) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [isExpired, setIsExpired] = useState(false)
  const videoUrl = getTaskVideoUrl(log)

  if (!videoUrl) return null

  const handleOpenChange = (nextOpen: boolean) => {
    if (nextOpen) {
      setIsExpired(false)
    }
    setOpen(nextOpen)
  }

  return (
    <>
      <button
        type='button'
        className='group flex items-center gap-1 text-left text-xs'
        onClick={() => handleOpenChange(true)}
      >
        <Play className='text-muted-foreground size-3' />
        <span className='text-foreground leading-snug group-hover:underline'>
          {t('Click to preview video')}
        </span>
      </button>
      <Dialog open={open} onOpenChange={handleOpenChange}>
        <DialogContent className='w-[96vw] max-w-5xl'>
          <DialogHeader>
            <DialogTitle>{t('Video Preview')}</DialogTitle>
            <DialogDescription>
              {t('Task ID:')} {log.task_id}
            </DialogDescription>
          </DialogHeader>

          <div className='space-y-3'>
            <p className='text-sm text-amber-600'>
              {t('Generated videos use temporary links. If they expire, they will no longer be displayed, so please save them as soon as possible.')}
            </p>
            <div className='max-h-[80vh] overflow-auto rounded-md border bg-muted/10'>
              {isExpired ? (
                <ExpiredVideoPlaceholder
                  label={t('Video expired')}
                  description={t('This temporary video link has expired.')}
                />
              ) : (
                <video
                  src={videoUrl}
                  className='mx-auto block max-h-[80vh] w-full object-contain'
                  controls
                  autoPlay
                  playsInline
                  onError={() => setIsExpired(true)}
                />
              )}
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </>
  )
}

export function useTaskLogsColumns(isAdmin: boolean): ColumnDef<TaskLog>[] {
  const { t } = useTranslation()
  return useMemo(() => createTaskLogsColumns(isAdmin, t), [isAdmin, t])
}

function createTaskLogsColumns(
  isAdmin: boolean,
  t: ReturnType<typeof useTranslation>['t']
): ColumnDef<TaskLog>[] {
  const columns: ColumnDef<TaskLog>[] = [
    {
      accessorKey: 'submit_time',
      header: t('Submit Time'),
      cell: ({ row }) => {
        const log = row.original
        const submitTime = row.getValue('submit_time') as number

        return (
          <div className='flex min-w-0 flex-col gap-0.5'>
            <span className='truncate font-mono text-xs tabular-nums'>
              {formatTimestampToDate(submitTime, 'seconds')}
            </span>
            {log.finish_time ? (
              <span className='text-muted-foreground/60 truncate font-mono text-[11px] tabular-nums'>
                {formatTimestampToDate(log.finish_time, 'seconds')}
              </span>
            ) : (
              <span className='text-muted-foreground/50 text-[11px]'>-</span>
            )}
          </div>
        )
      },
      size: 180,
    },
  ]

  if (isAdmin) {
    columns.push(createChannelColumn<TaskLog>({ headerLabel: t('Channel') }), {
      id: 'user',
      header: t('User'),
      accessorFn: (row) => row.username || row.user_id,
      cell: function UserCell({ row }) {
        const { sensitiveVisible, setSelectedUserId, setUserInfoDialogOpen } =
          useUsageLogsContext()
        const log = row.original
        const displayName = log.username || String(log.user_id || '?')

        return (
          <button
            type='button'
            className='flex items-center gap-1.5 text-left'
            onClick={(e) => {
              e.stopPropagation()
              setSelectedUserId(log.user_id)
              setUserInfoDialogOpen(true)
            }}
          >
            <Avatar className='ring-border/60 size-6 ring-1 max-sm:hidden'>
              <AvatarFallback
                className={cn(
                  'text-[11px] font-semibold',
                  !sensitiveVisible && 'bg-muted text-muted-foreground'
                )}
                style={
                  sensitiveVisible ? getUserAvatarStyle(displayName) : undefined
                }
              >
                {sensitiveVisible ? getUserAvatarFallback(displayName) : '•'}
              </AvatarFallback>
            </Avatar>
            <span className='text-muted-foreground truncate text-sm hover:underline'>
              {sensitiveVisible ? displayName : '••••'}
            </span>
          </button>
        )
      },
    })
  }

  columns.push(
    {
      accessorKey: 'task_id',
      header: t('Task ID'),
      cell: ({ row }) => {
        const log = row.original
        const taskId = row.getValue('task_id') as string
        if (!taskId) {
          return <span className='text-muted-foreground/60 text-xs'>-</span>
        }
        return (
          <div className='flex max-w-[170px] flex-col gap-0.5'>
            <StatusBadge
              label={taskId}
              copyText={taskId}
              variant='neutral'
              size='sm'
              className='border-border/60 bg-muted/30 !text-foreground max-w-full truncate rounded-md border px-1.5 py-0.5 font-mono'
            />
            <span className='text-muted-foreground/60 truncate text-[11px]'>
              {t(log.platform)} · {t(taskActionMapper.getLabel(log.action))}
            </span>
          </div>
        )
      },
      meta: { mobileTitle: true },
    },
    {
      id: 'origin_model_name',
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title={t('Model Name')} />
      ),
      accessorFn: (row) => getOriginModelName(row),
      cell: ({ row }) => {
        const log = row.original
        const modelName = getOriginModelName(log)

        if (!modelName) {
          return <span className='text-muted-foreground/60 text-xs'>-</span>
        }

        return (
          <div className='flex max-w-[220px] flex-col gap-0.5'>
            <StatusBadge
              label={modelName}
              copyText={modelName}
              size='sm'
              showDot={false}
              className='border-border/60 bg-muted/30 text-foreground max-w-full truncate rounded-md border px-1.5 py-0.5'
            />
          </div>
        )
      },
      meta: { label: t('Model Name') },
    },
    createDurationColumn<TaskLog>({
      submitTimeKey: 'submit_time',
      finishTimeKey: 'finish_time',
      unit: 'seconds',
      headerLabel: t('Duration'),
      warningThresholdSec: 300,
    }),
    {
      accessorKey: 'status',
      header: t('Status'),
      cell: ({ row }) => {
        const status = row.getValue('status') as string
        return (
          <StatusBadge
            label={row.original.platform === 'mmseqs' && status === TASK_STATUS.SUCCESS ? 'COMPLETE' : t(taskStatusMapper.getLabel(status, status || 'Submitting'))}
            variant={taskStatusMapper.getVariant(status)}
            size='sm'
            copyable={false}
            className='-ml-1.5'
          />
        )
      },
    },
    createProgressColumn<TaskLog>({ headerLabel: t('Progress') }),
    {
      accessorKey: 'fail_reason',
      header: t('Details'),
      cell: function DetailsCell({ row }) {
        const log = row.original
        const failReason = row.getValue('fail_reason') as string
        const status = log.status
        const [dialogOpen, setDialogOpen] = useState(false)
        const { copiedText, copyToClipboard } = useCopyToClipboard()

        const isSunoSuccess =
          log.platform === 'suno' && status === TASK_STATUS.SUCCESS
        if (isSunoSuccess) {
          const data = parseTaskData(log.data)
          if (
            data.some(
              (c) =>
                c &&
                typeof c === 'object' &&
                (c as Record<string, unknown>).audio_url
            )
          ) {
            return <AudioPreviewCell log={log} />
          }
        }

        const isVideoTask =
          log.action === TASK_ACTIONS.GENERATE ||
          log.action === TASK_ACTIONS.TEXT_GENERATE ||
          log.action === TASK_ACTIONS.FIRST_TAIL_GENERATE ||
          log.action === TASK_ACTIONS.REFERENCE_GENERATE ||
          log.action === TASK_ACTIONS.REMIX_GENERATE
        const isSuccess = status === TASK_STATUS.SUCCESS

        if (log.platform === 'mmseqs') {
          const properties = parseTaskProperties(log.properties)
          const request = parseTaskProperties(properties?.mmseqs_request)
          const result = parseTaskProperties(log.data)
          const results = Array.isArray(result?.results) ? result.results : []
          const channelIds = isAdmin ? log.mmseqs_channel_ids : undefined
          const queries = Array.isArray(request?.queries) && request.queries.length > 0
            ? request.queries.map((query: unknown, index: number) => [`q${index + 1}`, query] as const)
            : [['q', request?.q] as const]
          const resultUrl = log.result_url?.trim()
          const downloadUrl = isSuccess && resultUrl && /^https?:\/\//i.test(resultUrl) ? resultUrl : undefined
          const fields = [
            ['User-Agent', properties?.user_agent],
            ['X-Teco-MSA-Tier', properties?.msa_tier],
            ['mode', request?.mode],
            ['email', request?.email],
            ...queries.map(([label, query], index) => [
              label,
              query,
              channelIds?.length === queries.length ? channelIds[index] : undefined,
            ] as const),
          ] as const
          return (
            <>
              <div className='flex flex-wrap items-center gap-2 text-xs'>
                <button type='button' className='inline-flex items-center gap-1 hover:underline' onClick={() => setDialogOpen(true)}>
                  <FileText className='size-3.5 shrink-0' aria-hidden='true' />
                  {t('Details')}
                </button>
                {downloadUrl && (
                  <a className='inline-flex items-center gap-1 hover:underline' href={downloadUrl} target='_blank' rel='noreferrer'>
                    <Download className='size-3.5 shrink-0' aria-hidden='true' />
                    {t('Download')}
                  </a>
                )}
              </div>
              <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
                <DialogContent className='max-h-[85dvh] min-w-0 overflow-y-auto sm:max-w-2xl'>
                  <DialogHeader>
                    <DialogTitle>{t('Details')}</DialogTitle>
                    <DialogDescription className='break-all'>
                      {t('Task ID:')} {log.task_id}
                    </DialogDescription>
                  </DialogHeader>
                  <dl className='min-w-0 divide-y text-sm'>
                    {fields.map(([label, value, channelId]) => (
                      <div key={label} className='grid min-w-0 gap-1 py-2 sm:grid-cols-[9rem_minmax(0,1fr)]'>
                        <dt className='text-muted-foreground break-words font-mono text-xs'>{label}</dt>
                        <dd className='min-w-0'>
                          {channelId !== undefined && (
                            <div className='text-muted-foreground mb-1 text-xs'>
                              {t('Channel')}: {channelId > 0 ? `#${channelId}` : t('No data available')}
                            </div>
                          )}
                          <pre className='max-h-52 overflow-auto whitespace-pre-wrap break-all font-mono text-xs'>
                            {typeof value === 'string' ? value || '""' : t('No data available')}
                          </pre>
                        </dd>
                      </div>
                    ))}
                    {downloadUrl && (
                      <div className='grid min-w-0 gap-1 py-2 sm:grid-cols-[9rem_minmax(0,1fr)]'>
                        <dt className='text-muted-foreground text-xs'>{t('Temporary download URL')}</dt>
                        <dd className='flex min-w-0 items-start gap-2 font-mono text-xs'>
                          <a className='min-w-0 break-all underline' href={downloadUrl} target='_blank' rel='noreferrer'>
                            {downloadUrl}
                          </a>
                          <Tooltip>
                            <TooltipTrigger
                              render={
                                <button
                                  type='button'
                                  aria-label={t('Copy Link')}
                                  className='hover:bg-muted inline-flex size-7 shrink-0 items-center justify-center rounded-md'
                                  onClick={() => void copyToClipboard(downloadUrl)}
                                />
                              }
                            >
                              {copiedText === downloadUrl ? (
                                <Check className='size-3.5' aria-hidden='true' />
                              ) : (
                                <Copy className='size-3.5' aria-hidden='true' />
                              )}
                            </TooltipTrigger>
                            <TooltipContent>{t('Copy Link')}</TooltipContent>
                          </Tooltip>
                        </dd>
                      </div>
                    )}
                  </dl>
                  {!!channelIds?.length && channelIds.length !== queries.length && (
                    <dl className='min-w-0 space-y-1 text-xs'>
                      {Array.from(channelIds.entries(), ([position, channelId]) => (
                        <div key={position} className='flex flex-wrap gap-x-2'>
                          <dt>{t('Result')} {position + 1}</dt>
                          <dd>{t('Channel')}: {channelId > 0 ? `#${channelId}` : t('No data available')}</dd>
                        </div>
                      ))}
                    </dl>
                  )}
                  {downloadUrl && results.length === 0 && typeof result?.expires_at === 'number' && result.expires_at > 0 && (
                    <p className='text-muted-foreground break-words font-mono text-xs'>
                      expires_at: {formatTimestampToDate(result.expires_at, 'seconds')}
                    </p>
                  )}
                  {results.length > 0 && (
                    <section className='min-w-0 space-y-2 text-xs'>
                      <h3 className='font-medium'>{t('Result')}</h3>
                      {results.map((value, index) => {
                        const item = parseTaskProperties(value)
                        if (!item) return null
                        const url = typeof item.download_url === 'string' && /^https?:\/\//i.test(item.download_url) ? item.download_url : undefined
                        return (
                          <div key={index} className='min-w-0 space-y-1 border-t pt-2'>
                            <div className='font-mono'>q{index + 1}: {String(item.status ?? '')}</div>
                            {url && <a className='block break-all underline' href={url} target='_blank' rel='noreferrer'>{url}</a>}
                            {typeof item.expires_at === 'number' && item.expires_at > 0 && (
                              <p className='text-muted-foreground break-words font-mono'>
                                expires_at: {formatTimestampToDate(item.expires_at, 'seconds')}
                              </p>
                            )}
                            {typeof item.message === 'string' && <p className='break-words'>{item.message}</p>}
                          </div>
                        )
                      })}
                    </section>
                  )}
                  {failReason && <p className='text-destructive break-words text-sm'>{failReason}</p>}
                </DialogContent>
              </Dialog>
            </>
          )
        }

        if (isSuccess && isVideoTask && getTaskVideoUrl(log)) {
          return <VideoPreviewCell log={log} />
        }

        if (!failReason) {
          return <span className='text-muted-foreground/60 text-xs'>-</span>
        }

        return (
          <>
            <button
              type='button'
              className='group flex max-w-[200px] items-center gap-1 text-left text-xs'
              onClick={() => setDialogOpen(true)}
              title={t('Click to view full error message')}
            >
              <span className='truncate leading-snug text-red-600 group-hover:underline dark:text-red-400'>
                {failReason}
              </span>
            </button>
            <FailReasonDialog
              failReason={failReason}
              open={dialogOpen}
              onOpenChange={setDialogOpen}
            />
          </>
        )
      },
      size: 200,
      maxSize: 220,
    }
  )

  return columns
}
