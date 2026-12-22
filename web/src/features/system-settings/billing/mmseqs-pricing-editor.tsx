import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Plus, Settings2, Trash2 } from 'lucide-react'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'

const perQueryPrefix = 'per_query:'
const pricingTerm = 'total_residue_count / 100 * '
const maxTiers = 16

type Tier = { id: number; limit: string; price: string }

function parseTiers(expression: string): Tier[] | null {
  if (!expression) return null
  const tiers: Tier[] = []
  const lines = expression.split('\n')
  for (const [index, line] of lines.entries()) {
    const fallback = index === lines.length - 1
    const tier = fallback ? 'fallback' : `tier_${index + 1}`
    const prefix = fallback ? '' : 'total_residue_count <= (\\d+) \\? '
    const term = `tier\\("${tier}", total_residue_count / 100 \\* (\\d+(?:\\.\\d+)?(?:e[+-]?\\d+)?)\\)`
    const match = line.match(new RegExp(`^${prefix}${term}${fallback ? '' : ' :'}$`))
    if (!match) return null
    tiers.push({ id: index, limit: fallback ? '' : match[1], price: match[fallback ? 1 : 2] })
  }
  return tiers
}

function buildExpression(tiers: Tier[]): string | null {
  let previous = 0
  const lines: string[] = []
  for (const [index, tier] of tiers.entries()) {
    const price = Number(tier.price)
    if (!tier.price.trim() || !Number.isFinite(price) || price < 0) return null
    if (index === tiers.length - 1) {
      lines.push(`tier("fallback", ${pricingTerm}${price})`)
    } else {
      const limit = Number(tier.limit)
      if (!Number.isSafeInteger(limit) || limit <= previous) return null
      lines.push(`total_residue_count <= ${limit} ? tier("tier_${index + 1}", ${pricingTerm}${price}) :`)
      previous = limit
    }
  }
  return lines.join('\n')
}

export function MMseqsPricingEditor(props: {
  id: string
  tier: string
  expression: string
  basePrice: string
  disabled: boolean
  onChange: (value: string) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const [mode, setMode] = useState('visual')
  const [perQuery, setPerQuery] = useState(false)
  const [tiers, setTiers] = useState<Tier[]>([])
  const [raw, setRaw] = useState('')
  const visual = buildExpression(tiers)
  const body = mode === 'visual' ? visual : raw.trim()
  const expression = body && perQuery ? perQueryPrefix + body : body

  function changeOpen(next: boolean) {
    if (next) {
      const scoped = props.expression.startsWith(perQueryPrefix)
      const saved = scoped ? props.expression.slice(perQueryPrefix.length) : props.expression
      const parsed = parseTiers(saved)
      setPerQuery(scoped)
      setMode(!saved || parsed ? 'visual' : 'raw')
      setTiers(parsed ?? [{ id: 0, limit: '', price: props.basePrice }])
      setRaw(saved)
    }
    setOpen(next)
  }

  function commit(value: string) {
    props.onChange(value)
    setOpen(false)
  }

  return (
    <Dialog open={open} onOpenChange={changeOpen}>
      <DialogTrigger
        render={<Button type='button' variant='outline' size='sm' disabled={props.disabled} className='h-auto min-h-8 justify-start whitespace-normal text-left' />}
      >
        <Settings2 />
        <span>{t('Special billing expression')}</span>
        {props.expression && <span className='text-muted-foreground text-xs'>({t('Enabled')})</span>}
      </DialogTrigger>
      <DialogContent className='max-h-[85dvh] overflow-y-auto sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{t('Special billing expression')} · {props.tier}</DialogTitle>
        </DialogHeader>
        <Tabs
          value={mode}
          onValueChange={(value) => {
            if (value === 'raw') setRaw(visual ?? raw)
            else {
              const parsed = parseTiers(raw.trim())
              if (raw.trim() && !parsed) return
              if (parsed) setTiers(parsed)
            }
            setMode(value)
          }}
        >
          <TabsList className='w-full'>
            <TabsTrigger value='visual' disabled={mode === 'raw' && !!raw.trim() && !parseTiers(raw.trim())}>
              {t('Visual Mode')}
            </TabsTrigger>
            <TabsTrigger value='raw'>{t('Raw expression')}</TabsTrigger>
          </TabsList>
        </Tabs>
        <div className='grid gap-2'>
          <Label htmlFor={`${props.id}-scope`}>{t('Billing scope')}</Label>
          <NativeSelect id={`${props.id}-scope`} value={perQuery ? 'query' : 'batch'} onChange={(event) => setPerQuery(event.target.value === 'query')}>
            <NativeSelectOption value='batch'>{t('Total residues across all queries')}</NativeSelectOption>
            <NativeSelectOption value='query'>{t('Residues per query')}</NativeSelectOption>
          </NativeSelect>
        </div>
        {mode === 'visual' ? (
          <div className='grid gap-3'>
            {tiers.map((tier, index) => {
              const fallback = index === tiers.length - 1
              return (
                <div key={tier.id} className='grid grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto] items-end gap-2'>
                  <div className='grid min-w-0 gap-2'>
                    <Label htmlFor={`${props.id}-limit-${tier.id}`}>{t('Residue upper limit')}</Label>
                    {fallback ? (
                      <Input id={`${props.id}-limit-${tier.id}`} value={t('Unlimited')} readOnly />
                    ) : (
                      <Input id={`${props.id}-limit-${tier.id}`} type='number' min={1} step={1} value={tier.limit}
                        onChange={(event) => setTiers(tiers.map((row) => row.id === tier.id ? { ...row, limit: event.target.value } : row))} />
                    )}
                  </div>
                  <div className='grid min-w-0 gap-2'>
                    <Label htmlFor={`${props.id}-price-${tier.id}`}>{t('USD per 100 residues')}</Label>
                    <Input id={`${props.id}-price-${tier.id}`} type='number' min={0} step='any' value={tier.price}
                      onChange={(event) => setTiers(tiers.map((row) => row.id === tier.id ? { ...row, price: event.target.value } : row))} />
                  </div>
                  <Button type='button' variant='ghost' size='icon' aria-label={t('Remove tier')} title={t('Remove tier')} disabled={fallback}
                    onClick={() => setTiers(tiers.filter((row) => row.id !== tier.id))}>
                    <Trash2 />
                  </Button>
                </div>
              )
            })}
            <Button type='button' variant='outline' size='sm' className='justify-self-start' disabled={tiers.length >= maxTiers}
              onClick={() => {
                const fallback = tiers.at(-1)
                if (!fallback) return
                setTiers([...tiers.slice(0, -1), { id: Math.max(...tiers.map((tier) => tier.id)) + 1, limit: '', price: fallback.price }, fallback])
              }}>
              <Plus /> {t('Add tier')}
            </Button>
            {visual === null && <p role='status' className='text-destructive text-sm'>{t('Enter increasing residue limits and non-negative prices.')}</p>}
          </div>
        ) : (
          <Textarea aria-label={t('Raw expression')} rows={6} maxLength={4096 - (perQuery ? perQueryPrefix.length : 0)}
            className='font-mono text-xs' placeholder='total_residue_count / 100 * 2' value={raw} onChange={(event) => setRaw(event.target.value)} />
        )}
        <DialogFooter>
          <Button type='button' variant='ghost' disabled={!props.expression} onClick={() => commit('')}>{t('Clear')}</Button>
          <Button type='button' variant='outline' onClick={() => setOpen(false)}>{t('Cancel')}</Button>
          <Button type='button' disabled={expression === null || new TextEncoder().encode(expression).length > 4096}
            onClick={() => { if (expression !== null) commit(expression) }}>{t('Save')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}