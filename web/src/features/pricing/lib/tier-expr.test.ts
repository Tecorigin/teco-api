import { describe, expect, it } from 'vitest'

import { parseTiersFromExpr } from './billing-expr'
import {
  evalExprLocally,
  generateExprFromVisualConfig,
  normalizeVisualConfig,
  tryParseVisualConfig,
} from './tier-expr'

describe('PDF page pricing tiers', () => {
  it('round-trips header existence, page price, and token fallback', () => {
    const config = normalizeVisualConfig({
      tiers: [
        {
          label: 'pdf',
          conditions: [
            { var: 'header', op: 'exists', value: 'X-MinerU-Pdf-Page-Count' },
          ],
          input_unit_cost: 0,
          output_unit_cost: 0,
          cache_mode: 'generic',
          pdf_page_unit_cost: 0.25,
        },
        {
          label: 'token',
          conditions: [],
          input_unit_cost: 2,
          output_unit_cost: 4,
          cache_mode: 'generic',
        },
      ],
    })
    const expression = generateExprFromVisualConfig(config)
    expect(tryParseVisualConfig(expression)).toEqual(config)
    expect(tryParseVisualConfig(`v1:${expression}`)).toEqual(config)
    expect(parseTiersFromExpr(expression)[0]).toMatchObject({
      conditions: config.tiers[0].conditions,
      pdfPagePrice: 0.25,
    })
    const extras = {
      cacheReadTokens: 0,
      cacheCreateTokens: 0,
      cacheCreate1hTokens: 0,
      imageTokens: 0,
      imageOutputTokens: 0,
      audioInputTokens: 0,
      audioOutputTokens: 0,
      asrInputSeconds: 0,
      imageGenerationCount: 0,
      videoGenerationSeconds: 0,
      speechSynthesisInputCharacters: 0,
      pdfPages: 0,
    }
    expect(evalExprLocally(expression, 1000, 100, extras)).toEqual({
      cost: 2400,
      matchedTier: 'token',
      error: null,
    })
    expect(
      evalExprLocally(
        expression,
        1000,
        100,
        { ...extras, pdfPages: 5 },
        { 'x-mineru-pdf-page-count': '5' }
      )
    ).toEqual({ cost: 1250000, matchedTier: 'pdf', error: null })
    expect(
      evalExprLocally(expression, 1000, 100, extras, {
        'X-MinerU-Pdf-Page-Count': '0',
      })
    ).toEqual({ cost: 0, matchedTier: 'pdf', error: null })
    expect(
      evalExprLocally(expression, 1000, 100, extras, {
        'X-MinerU-Pdf-Page-Count': '5',
      })
    ).toEqual({ cost: 1250000, matchedTier: 'pdf', error: null })
    expect(
      evalExprLocally(
        expression,
        1000,
        100,
        { ...extras, pdfPages: 5 },
        { 'X-MinerU-Pdf-Page-Count': '0' }
      )
    ).toEqual({ cost: 0, matchedTier: 'pdf', error: null })
  })

  it('preserves a header and token-length condition on the same tier', () => {
    const config = normalizeVisualConfig({
      tiers: [
        {
          label: 'pdf-short',
          conditions: [
            { var: 'header', op: 'exists', value: 'X-MinerU-Pdf-Page-Count' },
            { var: 'len', op: '<=', value: 10000 },
          ],
          input_unit_cost: 0,
          output_unit_cost: 0,
          cache_mode: 'generic',
          pdf_page_unit_cost: 0.25,
        },
        {
          label: 'token',
          conditions: [],
          input_unit_cost: 2,
          output_unit_cost: 4,
          cache_mode: 'generic',
        },
      ],
    })
    expect(tryParseVisualConfig(generateExprFromVisualConfig(config))).toEqual(
      config
    )
    expect(
      parseTiersFromExpr(generateExprFromVisualConfig(config))[0].conditions
    ).toEqual(config.tiers[0].conditions)
  })
})
