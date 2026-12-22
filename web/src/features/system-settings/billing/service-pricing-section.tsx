import { useForm } from 'react-hook-form'
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { SettingsPageFormActions } from '../components/settings-page-context'
import { SettingsSection } from '../components/settings-section'
import { useUpdateOption } from '../hooks/use-update-option'
import { MMseqsPricingEditor } from './mmseqs-pricing-editor'

const mmseqsFields = [
  {
    id: 'fast',
    option: 'service_price_setting.mmseqs_fast_per_100_characters',
  },
  { id: 'standard', option: 'service_price_setting.mmseqs_per_100_characters' },
  {
    id: 'deep',
    option: 'service_price_setting.mmseqs_deep_per_100_characters',
  },
] as const

type Tier = (typeof mmseqsFields)[number]['id']

function isValidPrice(value: string) {
  const amount = Number(value)
  return value.trim() !== '' && Number.isFinite(amount) && amount >= 0
}

export function ServicePricingSection({
  prices,
  expressions,
  dailyFreeQueries,
}: {
  prices: Record<Tier, number>
  expressions: Record<Tier, string>
  dailyFreeQueries: number
}) {
  const { t } = useTranslation()
  const updateOption = useUpdateOption()
  const services = [
    {
      id: 'mmseqs',
      name: 'MMseqs / MSA & Pair',
      unit: t('USD per 100 residues'),
      fields: mmseqsFields.map((field) => ({
        ...field,
        name: `mmseqs-${field.id}`,
        price: prices[field.id],
      })),
    },
  ]
  const fields = services.flatMap((service) => service.fields)
  const defaults = Object.fromEntries(
    fields.flatMap(({ id, price, name }) => [[name, String(price)], [`${name}-expression`, expressions[id] ?? '']])
  )
  const form = useForm<Record<string, string>>({
    defaultValues: { ...defaults, dailyFreeQueries: String(dailyFreeQueries) },
    values: { ...defaults, dailyFreeQueries: String(dailyFreeQueries) },
    resetOptions: { keepDirtyValues: true },
  })
  const draft = form.watch()
  const { dirtyFields, isSubmitting } = form.formState
  const validFreeQueries = (value: string) => /^\d+$/.test(value) && Number(value) <= 1000000
  const canSave =
    validFreeQueries(draft.dailyFreeQueries) &&
    fields.every(({ name }) => isValidPrice(draft[name])) &&
    ((dirtyFields.dailyFreeQueries && Number(draft.dailyFreeQueries) !== dailyFreeQueries) || fields.some(
      ({ id, price, name }) =>
        (dirtyFields[name] && Number(draft[name]) !== price) ||
        (dirtyFields[`${name}-expression`] && draft[`${name}-expression`]?.trim() !== (expressions[id] ?? ''))
    ))

  const save = form.handleSubmit(async (values) => {
    if (!canSave || isSubmitting) return
    const updates = fields.flatMap(({ id, price, name, option }) => [
      { name, option, value: String(Number(values[name])), previous: String(price) },
      { name: `${name}-expression`, option: `service_price_setting.mmseqs_${id}_expression`, value: values[`${name}-expression`].trim(), previous: expressions[id] ?? '' },
    ])
    updates.push({ name: 'dailyFreeQueries', option: 'service_price_setting.mmseqs_daily_free_queries', value: String(Number(values.dailyFreeQueries)), previous: String(dailyFreeQueries) })
    for (const { name, option, value, previous } of updates) {
      if (!dirtyFields[name] || value === previous) continue
      try {
        const result = await updateOption.mutateAsync({ key: option, value })
        if (!result.success) return
        form.resetField(name, { defaultValue: value })
      } catch {
        return
      }
    }
  })

  return (
    <SettingsSection title={t('Service Pricing')}>
      <form onSubmit={save} className='divide-y'>
        <SettingsPageFormActions
          onSave={() => void save()}
          isSaving={isSubmitting}
          isSaveDisabled={!canSave}
        />
        {services.map((service) => (
          <fieldset
            key={service.id}
            aria-labelledby={`${service.id}-pricing`}
            disabled={isSubmitting}
            className='min-w-0 py-5 first:pt-0'
          >
            <div className='grid gap-4 lg:grid-cols-[minmax(9rem,1fr)_minmax(0,3fr)]'>
              <div>
                <h3
                  id={`${service.id}-pricing`}
                  className='text-sm font-semibold'
                >
                  {service.name}
                </h3>
                <p className='text-muted-foreground mt-1 text-xs'>
                  {service.unit}
                </p>
                <div className='mt-3 grid max-w-xs gap-2'>
                  <Label htmlFor='mmseqs-daily-free'>{t('Daily free queries per user')}</Label>
                  <Input id='mmseqs-daily-free' type='number' min={0} max={1000000} step={1}
                    {...form.register('dailyFreeQueries', { validate: validFreeQueries })} />
                </div>
              </div>
              <div className='grid grid-cols-[repeat(auto-fit,minmax(min(100%,8rem),1fr))] gap-4'>
                {service.fields.map(({ id, name }) => (
                  <div key={id} className='grid min-w-0 gap-2'>
                    <Label htmlFor={`${service.id}-price-${id}`}>{id}</Label>
                    <Input
                      id={`${service.id}-price-${id}`}
                      type='number'
                      min={0}
                      step='any'
                      required
                      aria-invalid={
                        Boolean(dirtyFields[name]) && !isValidPrice(draft[name])
                      }
                      {...form.register(name, { validate: isValidPrice })}
                    />
                    <input type='hidden' {...form.register(`${name}-expression`)} />
                    <MMseqsPricingEditor
                      id={`${name}-expression`}
                      tier={id}
                      expression={draft[`${name}-expression`] ?? ''}
                      basePrice={draft[name]}
                      disabled={isSubmitting}
                      onChange={(value) => form.setValue(`${name}-expression`, value, { shouldDirty: true })}
                    />
                  </div>
                ))}
              </div>
            </div>
          </fieldset>
        ))}
      </form>
    </SettingsSection>
  )
}
