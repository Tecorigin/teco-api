import { Server } from 'lucide-react'

import { getLobeIcon } from '@/lib/lobe-icon'
import { cn } from '@/lib/utils'

import { CHANNEL_TYPE_MMSEQS, CHANNEL_TYPE_OPTIONS } from '../constants'
import { getChannelTypeIcon } from '../lib/channel-utils'

export function ChannelTypeLogo(props: {
  type: number
  size?: number
  className?: string
}) {
  const size = props.size ?? 16

  if (props.type === CHANNEL_TYPE_MMSEQS) {
    return (
      <img
        src='/logo.png'
        alt=''
        width={size}
        height={size}
        className={cn('shrink-0 object-contain', props.className)}
      />
    )
  }

  if (!CHANNEL_TYPE_OPTIONS.some((option) => option.value === props.type)) {
    return (
      <Server
        className={cn('text-muted-foreground shrink-0', props.className)}
        size={size}
        aria-hidden='true'
      />
    )
  }

  return (
    <span className={cn('inline-flex shrink-0', props.className)}>
      {getLobeIcon(`${getChannelTypeIcon(props.type)}.Color`, size)}
    </span>
  )
}