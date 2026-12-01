package spaces

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

var mediaMarker = regexp.MustCompile(`gobot-asset://([0-9a-f-]{36})`)

func MediaDocument(document, base, query string, preview bool) string {
	config, _ := json.Marshal(map[string]any{"baseURL": base, "query": query, "preview": preview})
	document = strings.Replace(document, "<head>", "<head><script>window.__goBotSpaceMedia="+string(config)+";</script>", 1)
	origin := ""
	if u, e := url.Parse(base); e == nil {
		origin = u.Scheme + "://" + u.Host
	}
	document = strings.Replace(document, "img-src data:", "img-src data: "+origin, 1)
	document = strings.Replace(document, "media-src 'none'", "media-src "+origin, 1)
	styles := regexp.MustCompile(`(?s)<style>(.*?)</style>`)
	variant := "original"
	if preview {
		variant = "thumbnail"
	}
	return styles.ReplaceAllStringFunc(document, func(style string) string {
		return mediaMarker.ReplaceAllString(style, base+"${1}/content?"+queryPrefix(query)+"variant="+variant)
	})
}

func queryPrefix(query string) string {
	if query == "" {
		return ""
	}
	return query + "&"
}
