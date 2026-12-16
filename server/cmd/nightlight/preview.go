package main

import (
	"bytes"
	"html/template"
	"net/url"
	"strings"
)

// A preview is what chat apps and social sites show for a shared link: a
// title, a line of description and a picture, client/static/og.png. The
// web app renders in the browser and link crawlers don't run scripts, so
// the server writes the preview into index.html's head as it serves it.
type preview struct {
	Title       string
	Description string
	URL         string
	Image       string
}

var previewTags = template.Must(template.New("preview").Parse(`
<title>{{.Title}}</title>
<meta name="description" content="{{.Description}}" />
<meta property="og:type" content="website" />
<meta property="og:site_name" content="Nightlight" />
<meta property="og:title" content="{{.Title}}" />
<meta property="og:description" content="{{.Description}}" />
<meta property="og:url" content="{{.URL}}" />
<meta property="og:image" content="{{.Image}}" />
<meta property="og:image:type" content="image/png" />
<meta property="og:image:width" content="1200" />
<meta property="og:image:height" content="630" />
<meta property="og:image:alt" content="Nightlight: playing cards, a chess pawn, game stones, a tile and a die on a green table" />
<meta name="twitter:card" content="summary_large_image" />
`))

// previewFor describes the page at path p, at the app's public address
// base. The links people share most are a table's and a friend link, so
// those say what they are. They don't name the game or the person:
// looking them up here would sidestep the API's limit on guessing table
// links, and the preview reaches anyone the link is passed to.
func previewFor(base *url.URL, p string) preview {
	pv := preview{
		Title:       "Nightlight · Play classic games with friends",
		Description: "Play chess, checkers, hearts, dice and other classic games in your browser, with friends or on your own. You don’t need an account, and there are no ads.",
	}
	switch {
	case strings.HasPrefix(p, "/t/"):
		pv.Title = "You’re invited to a game on Nightlight"
		pv.Description = "Open the link to take a seat at the table. It plays in your browser, and you don’t need an account."
	case strings.HasPrefix(p, "/add/"):
		pv.Title = "Be friends on Nightlight"
		pv.Description = "Open the link to add a friend on Nightlight, where you can invite each other to chess, hearts and other classic games."
	}
	pv.URL = base.ResolveReference(&url.URL{Path: p}).String()
	pv.Image = base.ResolveReference(&url.URL{Path: "/og.png"}).String()
	return pv
}

// withPreview puts pv's tags at the end of page's head. A page without a
// head is left as it is.
func withPreview(page []byte, pv preview) []byte {
	i := bytes.Index(page, []byte("</head>"))
	if i < 0 {
		return page
	}
	var tags bytes.Buffer
	if err := previewTags.Execute(&tags, pv); err != nil {
		return page
	}
	out := make([]byte, 0, len(page)+tags.Len())
	out = append(out, page[:i]...)
	out = append(out, tags.Bytes()...)
	return append(out, page[i:]...)
}
