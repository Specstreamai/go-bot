// UI fixture proxies model operations to the real Go Host QA handlers.
const http = require('node:http')
const { once } = require('node:events')
const { startFixture } = require('./controller-fixture.cjs')
async function startModelOAuthFixture({ host = 'http://127.0.0.1:18085', port = 0, ...options } = {}) {
 const base = await startFixture(options)
 const server = http.createServer(async (req, res) => {
  const target = req.url.startsWith('/v1/settings/models') || req.url.startsWith('/__test/') ? host : base.origin
  const upstream = http.request(target + req.url, { method: req.method, headers: req.headers }, reply => { res.writeHead(reply.statusCode, reply.headers); reply.pipe(res) })
  upstream.on('error', () => { res.writeHead(502); res.end() }); req.pipe(upstream)
 })
 server.listen(port, '127.0.0.1'); await once(server, 'listening')
 return { origin: 'http://127.0.0.1:' + server.address().port, async close() { server.closeAllConnections(); await new Promise(resolve => server.close(resolve)); await base.close() } }
}
module.exports = { startModelOAuthFixture }
if (require.main === module) startModelOAuthFixture({ host: process.env.MODEL_OAUTH_HOST || 'http://127.0.0.1:18084', port: Number(process.env.MODEL_OAUTH_PORT || 8095), webRoot: require('node:path').resolve(__dirname, '../../frontend/dist') }).then(f => { console.log(f.origin); process.on('SIGTERM', () => f.close().then(() => process.exit(0))) })
