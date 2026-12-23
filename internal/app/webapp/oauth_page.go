package webapp

import (
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/accesstoken"
)

// The consent pages are plain server-rendered HTML rather than SPA views:
// they must work in the window an AI app opens, before any sign-in, and must
// never be framed, which the Mini App itself has to allow.

// oauthText picks the page language from Accept-Language: Chinese for a zh
// browser, English otherwise.
func oauthText(r *http.Request, en, zh string) string {
	if oauthPageChinese(r) {
		return zh
	}
	return en
}

func oauthPageChinese(r *http.Request) bool {
	first, _, _ := strings.Cut(r.Header.Get("Accept-Language"), ",")
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(first)), "zh")
}

type oauthPage struct {
	Lang    string
	Title   string
	Message string
	// Lines follow Message as separate paragraphs.
	Lines []string
	// Link is a button that leaves the page, such as Sign in.
	LinkText string
	LinkURL  string
	Consent  *oauthConsentForm
}

type oauthConsentForm struct {
	Allow, Deny string
	// Suggest labels a ticked box that also lets the app suggest cards; empty
	// when the app did not ask for that.
	Suggest string
	Fields  map[string]string
}

var oauthPageTemplate = template.Must(template.New("oauth").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<title>{{.Title}}</title>
<style>
:root { color-scheme: light dark; --bg: #fffcf0; --ink: #100f0f; --line: #6f6e69; --accent: #205ea6; --accent-ink: #fffcf0; font-family: system-ui, sans-serif; line-height: 1.6; }
body { margin: 0; padding: 2rem 1rem; display: flex; justify-content: center; background: var(--bg); color: var(--ink); }
main { max-width: 32rem; width: 100%; }
h1 { font-size: 1.4rem; margin: 0 0 1rem; }
p { margin: 0 0 1rem; }
label { display: flex; gap: .6rem; align-items: flex-start; }
input[type=checkbox] { margin-top: .35rem; accent-color: var(--accent); }
.actions { display: flex; gap: .75rem; flex-wrap: wrap; margin-top: 1.5rem; }
button, a.button { font: inherit; padding: .7rem 1.4rem; border-radius: .5rem; border: 1px solid var(--line); background: transparent; color: inherit; text-decoration: none; cursor: pointer; }
button.primary, a.button { background: var(--accent); border-color: var(--accent); color: var(--accent-ink); }
@media (prefers-color-scheme: dark) { :root { --bg: #100f0f; --ink: #cecdc3; --line: #878580; --accent: #66a0c8; --accent-ink: #100f0f; } }
</style>
</head>
<body>
<main>
<h1>{{.Title}}</h1>
{{with .Message}}<p>{{.}}</p>{{end}}
{{range .Lines}}<p>{{.}}</p>{{end}}
{{with .Consent}}
<form method="post" action="/oauth/authorize">
{{range $name, $value := .Fields}}<input type="hidden" name="{{$name}}" value="{{$value}}">
{{end}}{{with .Suggest}}<p><label><input type="checkbox" name="suggest_cards" value="1" checked> {{.}}</label></p>
{{end}}<div class="actions">
<button class="primary" type="submit" name="decision" value="allow">{{.Allow}}</button>
<button type="submit" name="decision" value="deny">{{.Deny}}</button>
</div>
</form>
{{end}}
{{if .LinkURL}}<div class="actions"><a class="button" href="{{.LinkURL}}">{{.LinkText}}</a></div>{{end}}
</main>
</body>
</html>
`))

func renderOAuthPage(w http.ResponseWriter, r *http.Request, status int, page oauthPage) {
	page.Lang = oauthText(r, "en", "zh-TW")
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(status)
	if err := oauthPageTemplate.Execute(w, page); err != nil {
		slog.ErrorContext(r.Context(), "failed to render oauth page", "error", err)
	}
}

func renderOAuthMessage(w http.ResponseWriter, r *http.Request, status int, msg string) {
	renderOAuthPage(w, r, status, oauthPage{Title: oauthText(r, "Cannot connect", "無法連線"), Message: msg})
}

func renderOAuthSignIn(w http.ResponseWriter, r *http.Request, signInURL string) {
	renderOAuthPage(w, r, http.StatusOK, oauthPage{
		Title:    oauthText(r, "Sign in to nihon-go-fsrs first", "請先登入 nihon-go-fsrs"),
		Message:  oauthText(r, "An app wants to read your learning progress. Sign in, and you will come back to this page to decide.", "有個 App 想讀取你的學習進度。登入後會回到這一頁，由你決定是否允許。"),
		LinkText: oauthText(r, "Sign in", "登入"),
		LinkURL:  signInURL,
	})
}

func renderOAuthConsent(w http.ResponseWriter, r *http.Request, req authorizeRequest, formToken string) {
	name := req.client.Name
	if name == "" {
		name = req.client.Host
	}
	app := name + " (" + req.client.Host + ")"
	back := req.redirectURI
	if u, err := url.Parse(req.redirectURI); err == nil {
		back = u.Host
	}
	consent := &oauthConsentForm{
		Allow: oauthText(r, "Allow", "允許"),
		Deny:  oauthText(r, "Deny", "拒絕"),
		Fields: map[string]string{
			"response_type": "code", "client_id": req.client.ID, "redirect_uri": req.redirectURI, "state": req.state,
			"code_challenge": req.challenge, "code_challenge_method": "S256", "scope": req.scope, "resource": req.resource,
			"form_token": formToken,
		},
	}
	limit := oauthText(r, " It cannot change anything.", "它無法修改任何東西。")
	if accesstoken.HasScope(req.scope, domain.ScopeCardsSuggest) {
		consent.Suggest = oauthText(r,
			"Also let it suggest sentences to practise. They wait in your mistakes notebook, and none becomes a card until you add it.",
			"也讓它建議要練習的句子。建議會放在錯誤本裡等你決定，你加入之前都不會變成卡片。")
		limit = oauthText(r, " It cannot change your progress.", "它無法修改你的學習進度。")
	}
	renderOAuthPage(w, r, http.StatusOK, oauthPage{
		Title: oauthText(r, "Let "+name+" read your progress?", "要讓 "+name+" 讀取你的學習進度嗎？"),
		Message: oauthText(r,
			app+" is asking to read today's reviews, where you are in your textbook, the items you miss most, and your recent study history."+limit,
			app+" 想讀取今天的複習量、課本進度、最常答錯的項目和最近的學習紀錄。"+limit),
		Lines: []string{
			oauthText(r, "Lesson titles and words from your textbooks are shared with it too.", "課本的課名和單字也會一併傳給它。"),
			oauthText(r, "You can disconnect it any time on the AI assistants page. After you choose, you go back to "+back+".", "你隨時可以在「AI 助理」頁面中斷連線。選擇後會回到 "+back+"。"),
		},
		Consent: consent,
	})
}
