export type SpaceMediaConfig = { baseURL: string; query: string; preview: boolean; labels?: Record<string, string> }
export function mediaDocument(html: string, config?: SpaceMediaConfig) {
  if (!config) return html
  const base = new URL(config.baseURL)
  const origin = base.protocol + '//' + base.host
  const setup = '<script>window.__goBotSpaceMedia=' + JSON.stringify(config).replace(/</g, '\\u003c') + ';</script>'
  return html.replace('<head>', '<head>' + setup)
    .replace('img-src data:', 'img-src data: blob: ' + origin)
    .replace("media-src 'none'", 'media-src ' + origin)
    .replace(/<style>([\s\S]*?)<\/style>/g, (_, css: string) => '<style>' + css.replace(/gobot-asset:\/\/([0-9a-f-]{36})/g, (_match: string, key: string) =>
      config.baseURL + key + '/content?' + (config.query ? config.query + '&' : '') + 'variant=' + (config.preview ? 'thumbnail' : 'original')) + '</style>')
}
export const mediaLabelKeys = ['Read-only preview', 'File unavailable.', 'Processing video…', 'Retry', 'Download'] as const
