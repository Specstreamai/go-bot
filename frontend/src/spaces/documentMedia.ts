export type SpaceMediaConfig = { baseURL: string; query: string; preview: boolean; labels?: Record<string, string> }
export function mediaDocument(html: string, config?: SpaceMediaConfig) {
  if (!config) return html
  const base = new URL(config.baseURL)
  const origin = base.protocol + '//' + base.host
  const account = new URLSearchParams(config.query).get('userId') ?? '-'
  const appBase = config.baseURL.replace(/\/assets\/$/, '/app/' + encodeURIComponent(account) + '/')
  const setup = '<script>window.__goBotSpaceMedia=' + JSON.stringify(config).replace(/</g, '\\u003c') + ';</script>'
  const policy = "default-src 'none'; script-src 'unsafe-inline' 'wasm-unsafe-eval' data: blob: " + appBase + "; style-src 'unsafe-inline' " + appBase + '; img-src data: blob: ' + appBase + ' ' + config.baseURL + '; media-src ' + appBase + ' ' + config.baseURL + '; font-src data: ' + appBase + '; connect-src ' + appBase + "; worker-src blob: " + appBase + "; frame-src 'none'; form-action 'none'; base-uri " + appBase
  const escape = (value: string) => value.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;')
  // Native modules, CSS, models and their sidecars resolve against the ordinary
  // published directory. Application source and resource layout stay untouched.
  return html.replace('<head>', '<head><meta http-equiv="Content-Security-Policy" content="' + escape(policy) + '"><base href="' + escape(appBase) + '">' + setup)
}
export const mediaLabelKeys = ['Read-only preview', 'File unavailable.', 'Processing video…', 'Retry', 'Download'] as const
