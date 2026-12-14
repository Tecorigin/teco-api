import { Link } from '@tanstack/react-router'
import { BookOpen, Copy, Loader2, Upload } from 'lucide-react'
import { useState } from 'react'
import { Trans, useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { api } from '@/lib/api'

const uploadPath = '/api/files/upload'
type UploadResult = { download_url: string; expires_at?: number }

export function TemporaryUpload() {
  const { t } = useTranslation()
  const [file, setFile] = useState<File | null>(null)
  const [result, setResult] = useState<UploadResult | null>(null)
  const [uploading, setUploading] = useState(false)
  const [showDocs, setShowDocs] = useState(false)

  async function upload() {
    if (!file || uploading) return
    setUploading(true)
    setResult(null)
    const form = new FormData()
    form.append('file', file)
    try {
      const response = await api.post<{
        success: boolean
        data?: UploadResult
      }>(uploadPath, form, { skipErrorHandler: true })
      if (!response.data.success || !response.data.data?.download_url) {
        toast.error(t('File upload failed'))
        return
      }
      setResult(response.data.data)
    } catch {
      toast.error(t('File upload failed'))
    } finally {
      setUploading(false)
    }
  }

  async function copy(value: string) {
    try {
      await navigator.clipboard.writeText(value)
      toast.success(t('Copied to clipboard'))
    } catch {
      toast.error(t('Failed to copy to clipboard'))
    }
  }

  const curl = `curl --fail-with-body '${window.location.origin}${uploadPath}' \\\n  -H "Authorization: Bearer $API_KEY" \\\n  -F 'file=@./example.png'`

  return (
    <Dialog>
      <DialogTrigger
        render={<Button type='button' variant='outline' size='sm' />}
      >
        <Upload />
        {t('Upload file')}
      </DialogTrigger>
      <DialogContent className='max-h-[calc(100dvh-2rem)] overflow-y-auto sm:max-w-xl'>
        <DialogHeader>
          <DialogTitle>{t('Upload file')}</DialogTitle>
        </DialogHeader>
        <form
          className='grid min-w-0 gap-3'
          onSubmit={(event) => {
            event.preventDefault()
            void upload()
          }}
        >
          <Input
            aria-label={t('File')}
            type='file'
            accept='.jpg,.jpeg,.png,.webp,.mp4,.mov'
            disabled={uploading}
            onChange={(event) => {
              setFile(event.currentTarget.files?.[0] ?? null)
              setResult(null)
            }}
          />
          <p className='text-muted-foreground text-xs'>
            JPEG / PNG / WebP ≤ 10 MB · MP4 / MOV ≤ 50 MB
          </p>
          <div className='flex flex-wrap gap-2'>
            <Button type='submit' disabled={!file || uploading}>
              {uploading ? <Loader2 className='animate-spin' /> : <Upload />}
              {t('Upload')}
            </Button>
            <Button
              type='button'
              variant='outline'
              aria-expanded={showDocs}
              onClick={() => setShowDocs(!showDocs)}
            >
              <BookOpen />
              {t('API 文档')}
            </Button>
          </div>
        </form>
        {result && (
          <div className='grid min-w-0 gap-2' aria-live='polite'>
            <label htmlFor='temporary-download-url'>
              {t('Temporary download URL')}
            </label>
            <div className='flex min-w-0 gap-2'>
              <Input
                id='temporary-download-url'
                className='min-w-0'
                readOnly
                value={result.download_url}
                onFocus={(event) => event.currentTarget.select()}
              />
              <Button
                type='button'
                variant='outline'
                size='icon'
                aria-label={t('Copy')}
                title={t('Copy')}
                onClick={() => void copy(result.download_url)}
              >
                <Copy />
              </Button>
            </div>
            {Boolean(result.expires_at) && (
              <p className='text-muted-foreground text-xs'>
                {t('Expires at')}:{' '}
                {new Date((result.expires_at ?? 0) * 1000).toLocaleString()}
              </p>
            )}
          </div>
        )}
        {showDocs && (
          <section className='grid min-w-0 gap-2 border-t pt-3'>
            <p>
              <Trans
                i18nKey='Set API_KEY to one of your existing gateway API keys.'
                components={{
                  keysLink: (
                    <Link
                      to='/keys'
                      className='text-primary underline underline-offset-2'
                    />
                  ),
                }}
              />
            </p>
            <div className='flex items-center justify-between gap-2'>
              <code>POST {uploadPath}</code>
              <Button
                type='button'
                size='sm'
                variant='outline'
                onClick={() => void copy(curl)}
              >
                <Copy />
                {t('Copy')}
              </Button>
            </div>
            <pre className='bg-muted overflow-x-auto rounded-md p-3 text-xs'>
              {curl}
            </pre>
            <pre className='bg-muted overflow-x-auto rounded-md p-3 text-xs'>
              {JSON.stringify(
                {
                  success: true,
                  data: {
                    download_url: ' https://tecoapi.thuwayteczz.com/d/signed',
                    expires_at: 1796889600,
                  },
                },
                null,
                2
              )}
            </pre>
          </section>
        )}
      </DialogContent>
    </Dialog>
  )
}
