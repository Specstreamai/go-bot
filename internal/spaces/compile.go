package spaces

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/evanw/esbuild/pkg/api"
)

const (
	MaxSource = 2 << 20
	MaxCSS    = 512 << 10
)

//go:embed media_runtime.js
var mediaRuntime string

//go:embed media_sdk.tsx
var mediaSDK string

type BundleManifest struct {
	Assets map[string]string `json:"assets"`
	Styles map[string]string `json:"styles,omitempty"`
}

const manifestStart = `<script id="go-bot-space-assets" type="application/json">`

func Manifest(html string) BundleManifest {
	m := BundleManifest{Assets: map[string]string{}, Styles: map[string]string{}}
	_, tail, ok := strings.Cut(html, manifestStart)
	if ok {
		raw, _, _ := strings.Cut(tail, "</script>")
		_ = json.Unmarshal([]byte(raw), &m)
	}
	return m
}
func Compile(ctx context.Context, source, css, modules string) (string, error) {
	return compileBundle(ctx, source, css, modules, "", "", nil)
}

type assetImporter func(context.Context, string, io.Reader) (Asset, error)

func compileBundle(ctx context.Context, source, css, modules, root, entry string, importAsset assetImporter) (string, error) {
	if len(source) == 0 || len(source) > MaxSource || len(css) > MaxCSS {
		return "", ErrInvalid
	}
	if e := ctx.Err(); e != nil {
		return "", e
	}
	manifest := BundleManifest{Assets: map[string]string{}, Styles: map[string]string{}}
	var manifestMu sync.Mutex
	base := modules
	if root != "" {
		base = filepath.Join(root, filepath.Dir(entry))
	}
	var files *os.Root
	if root != "" {
		var e error
		files, e = os.OpenRoot(root)
		if e != nil {
			return "", e
		}
		defer files.Close()
	}
	readFile := func(path string) (*os.File, error) {
		if files == nil {
			return nil, errors.New("Local resources require a workspace sourcePath")
		}
		rel, e := filepath.Rel(root, path)
		if e != nil {
			return nil, e
		}
		f, e := files.OpenFile(rel, os.O_RDONLY|syscall.O_NONBLOCK, 0)
		if e != nil {
			return nil, e
		}
		stat, e := f.Stat()
		if e != nil || !stat.Mode().IsRegular() {
			f.Close()
			return nil, ErrInvalid
		}
		return f, nil
	}
	plugin := api.Plugin{Name: "space-boundary", Setup: func(b api.PluginBuild) {
		b.OnResolve(api.OnResolveOptions{Filter: ".*"}, func(a api.OnResolveArgs) (api.OnResolveResult, error) {
			switch a.Path {
			case "space-app", "@go-bot/spaces", "space-runtime":
				return api.OnResolveResult{Path: a.Path, Namespace: "space"}, nil
			case "space-style":
				return api.OnResolveResult{Path: "__inline_style__.css", Namespace: "space-css"}, nil
			}
			if a.Importer == "" || a.Namespace == "space" || a.Namespace == "space-css" {
				if a.Namespace == "space-css" && a.Kind == api.ResolveCSSURLToken && (strings.HasPrefix(a.Path, "data:") || strings.HasPrefix(a.Path, "#")) {
					return api.OnResolveResult{Path: a.Path, External: true}, nil
				}
				if a.Path == "react" || a.Path == "react-dom/client" {
					return api.OnResolveResult{}, nil
				}
				if strings.HasPrefix(a.Path, "./") || strings.HasPrefix(a.Path, "../") {
					path := filepath.Clean(filepath.Join(a.ResolveDir, a.Path))
					if strings.EqualFold(filepath.Ext(path), ".css") {
						return api.OnResolveResult{Path: path, Namespace: "space-css"}, nil
					}
					if importAsset == nil {
						return api.OnResolveResult{}, fmt.Errorf("Import media through a workspace sourcePath: %s", a.Path)
					}
					f, e := readFile(path)
					if e != nil {
						return api.OnResolveResult{}, fmt.Errorf("Cannot read space resource %s: %w", a.Path, e)
					}
					defer f.Close()
					asset, e := importAsset(ctx, filepath.Base(path), f)
					if e != nil {
						return api.OnResolveResult{}, e
					}
					relative, e := filepath.Rel(base, path)
					if e != nil {
						return api.OnResolveResult{}, e
					}
					manifestMu.Lock()
					manifest.Assets[filepath.ToSlash(relative)] = asset.ID
					manifestMu.Unlock()
					token := "gobot-asset://" + asset.ID
					if a.Kind == api.ResolveCSSURLToken {
						return api.OnResolveResult{Path: token, External: true}, nil
					}
					return api.OnResolveResult{Path: asset.ID, Namespace: "space-asset"}, nil
				}
				return api.OnResolveResult{}, fmt.Errorf("unsupported space import %q; use React, @go-bot/spaces and local media/CSS", a.Path)
			}
			return api.OnResolveResult{}, nil
		})
		b.OnLoad(api.OnLoadOptions{Filter: ".*", Namespace: "space-asset"}, func(a api.OnLoadArgs) (api.OnLoadResult, error) {
			encoded, _ := json.Marshal("gobot-asset://" + a.Path)
			code := "export default " + string(encoded)
			return api.OnLoadResult{Contents: &code, Loader: api.LoaderJS}, nil
		})
		b.OnLoad(api.OnLoadOptions{Filter: ".*", Namespace: "space-css"}, func(a api.OnLoadArgs) (api.OnLoadResult, error) {
			text, dir := css, base
			if a.Path != "__inline_style__.css" {
				f, e := readFile(a.Path)
				if e != nil {
					return api.OnLoadResult{}, e
				}
				defer f.Close()
				raw, e := io.ReadAll(io.LimitReader(f, MaxCSS+1))
				if e != nil || len(raw) > MaxCSS {
					return api.OnLoadResult{}, ErrInvalid
				}
				text = string(raw)
				dir = filepath.Dir(a.Path)
				rel, _ := filepath.Rel(base, a.Path)
				manifestMu.Lock()
				manifest.Styles[filepath.ToSlash(rel)] = text
				manifestMu.Unlock()
			}
			return api.OnLoadResult{Contents: &text, Loader: api.LoaderCSS, ResolveDir: dir}, nil
		})
		b.OnLoad(api.OnLoadOptions{Filter: ".*", Namespace: "space"}, func(a api.OnLoadArgs) (api.OnLoadResult, error) {
			code := source
			if a.Path == "@go-bot/spaces" {
				code = mediaSDK
			}
			if a.Path == "space-runtime" {
				code = `import React from 'react';window.goBotSpace.createElement=(...args)=>window.goBotSpace.element(React.createElement,...args);`
			}
			return api.OnLoadResult{Contents: &code, Loader: api.LoaderTSX, ResolveDir: base}, nil
		})
	}}
	result := api.Build(api.BuildOptions{Stdin: &api.StdinOptions{Contents: `import 'space-runtime';import 'space-style';import React from 'react';import {createRoot} from 'react-dom/client';import App from 'space-app';createRoot(document.getElementById('root')).render(React.createElement(App));`, ResolveDir: base, Loader: api.LoaderJS}, NodePaths: []string{modules}, Outfile: "/space-bundle.js", Bundle: true, Write: false, Format: api.FormatIIFE, Platform: api.PlatformBrowser, JSX: api.JSXTransform, JSXFactory: "window.goBotSpace.createElement", Define: map[string]string{"process.env.NODE_ENV": `"production"`}, MinifyWhitespace: true, Plugins: []api.Plugin{plugin}, LogLevel: api.LogLevelSilent})
	if e := ctx.Err(); e != nil {
		return "", e
	}
	if len(result.Errors) > 0 {
		return "", fmt.Errorf("space_build_failed: %s", result.Errors[0].Text)
	}
	js, styles := "", ""
	for _, out := range result.OutputFiles {
		if strings.HasSuffix(out.Path, ".css") {
			styles += string(out.Contents)
		} else if strings.HasSuffix(out.Path, ".js") {
			js = string(out.Contents)
		}
	}
	if len(styles) > MaxCSS {
		return "", fmt.Errorf("space_build_failed: combined CSS exceeds %d bytes", MaxCSS)
	}
	if js == "" {
		return "", errors.New("space_build_failed")
	}
	encoded, _ := json.Marshal(manifest)
	js = strings.ReplaceAll(js, "</", "<\\/")
	return `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1,viewport-fit=cover"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline' data:; style-src 'unsafe-inline'; img-src data:; media-src 'none'; font-src data:; connect-src 'none'; frame-src 'none'; form-action 'none'; base-uri 'none'">` + manifestStart + string(encoded) + `</script><style>body{margin:0;font-family:system-ui;color:#20242c;background:#fff}*{box-sizing:border-box}button,input,textarea,select{font:inherit}button{cursor:pointer}main{margin:auto}input,textarea{max-width:100%}` + strings.ReplaceAll(styles, "<", "\\3c ") + `</style></head><body><div id="root"></div><script>` + bridgeJS + mediaRuntime + `</script><script>` + js + `</script></body></html>`, nil
}

const bridgeJS = `(()=>{
const pending=new Map();
const newId=()=>{const b=crypto.getRandomValues(new Uint8Array(16));b[6]=(b[6]&15)|64;b[8]=(b[8]&63)|128;const h=[...b].map(v=>v.toString(16).padStart(2,'0')).join('');return h.slice(0,8)+'-'+h.slice(8,12)+'-'+h.slice(12,16)+'-'+h.slice(16,20)+'-'+h.slice(20)};
const receive=e=>{const m=e.data;if(window.parent!==window&&e.source!==window.parent)return;if(!m||m.channel!=='go-bot-space-result')return;const p=pending.get(m.id);if(!p)return;pending.delete(m.id);clearTimeout(p.timer);m.error?p.reject(Object.assign(new Error(m.error),{code:m.code})):p.resolve(m.value)};
window.addEventListener('message',receive);
window.goBotSpaceReceive=m=>receive({data:m,source:window.parent});
function call(method,args,timeout=20000){return new Promise((resolve,reject)=>{const id=newId();const timer=setTimeout(()=>{pending.delete(id);reject(new Error('Space request timed out'))},timeout);pending.set(id,{resolve,reject,timer});const m={channel:'go-bot-space',id,method,args};if(window.ReactNativeWebView)window.ReactNativeWebView.postMessage(JSON.stringify(m));else window.parent.postMessage(m,'*')})}
window.goBotSpace={
 __call:call,
 newId,
 data:{read:()=>call('data.read',{}),write:value=>call('data.write',{value})},
 actions:{invoke:(name,args={},requestKey=newId())=>call('actions.invoke',{name,args,requestKey})},
 actionRuns:{get:id=>call('actionRuns.get',{id})},
 subscribe:(listener,interval=5000)=>{let live=true,last='';const tick=()=>call('state.read',{}).then(s=>{if(live&&s.sequence!==last){last=s.sequence;listener(s)}},()=>{});const timer=setInterval(tick,Math.max(2000,interval));tick();return()=>{live=false;clearInterval(timer)}}
};
})();`
