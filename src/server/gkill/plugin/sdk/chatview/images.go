package chatview

import (
	"html"
	"regexp"
)

// imageDataURIPattern は埋め込みを許す画像の形。svg はスクリプトを持てるので入れない。
var imageDataURIPattern = regexp.MustCompile(`^data:image/(?:png|jpeg|gif|webp);base64,[A-Za-z0-9+/]+={0,2}$`)

// isImageDataURI は本文に埋め込んでよい画像の data URI かを返す。
func isImageDataURI(uri string) bool {
	return imageDataURIPattern.MatchString(uri)
}

// imageStyle は画像の見た目。head の CSS に足すと画像を使わないプラグインの出力まで変わるので、要素に直接書く。
// 高さは px で止める（iframe の高さは中身に合わせて伸びるので、vh で書くと大きくなり続ける）。
const imageStyle = `display:block;max-width:100%;max-height:480px;margin:6px 0;border-radius:6px`

// attachmentImageStyle は、中身が届く前の画像にも高さを持たせる。
// 高さが無いと、見える位置にあるかを画面の側が判定できず、届いたときの動きも大きくなる。
const attachmentImageStyle = imageStyle + `;min-height:48px`

// images は画像か動画を並べる。Summary があれば折りたたみに入れる（開くまで見えない）。
func (r *renderer) images(b Block) {
	if len(b.Images) == 0 {
		return
	}
	if b.Summary != "" {
		r.sb.WriteString(`<details><summary>` + html.EscapeString(b.Summary) + `</summary>`)
	}
	for _, image := range b.Images {
		if image.AttachmentKey != "" {
			r.attachment(b.Kind, image)
			continue
		}
		if b.Kind == KindVideos || !isImageDataURI(image.DataURI) {
			if image.Alt != "" {
				r.div("notice", html.EscapeString(image.Alt))
			}
			continue
		}
		r.sb.WriteString(`<img style="` + imageStyle + `" alt="` + html.EscapeString(image.Alt) + `" src="` + image.DataURI + `">`)
	}
	if b.Summary != "" {
		r.sb.WriteString(`</details>`)
	}
}

// attachment は添付の画像か動画を描く。src は書かない（gkill の画面が data-gkill-attachment を見て中身を入れる）。
func (r *renderer) attachment(kind Kind, image Image) {
	key, name := html.EscapeString(image.AttachmentKey), html.EscapeString(image.Alt)
	if kind == KindVideos {
		r.sb.WriteString(`<video style="` + imageStyle + `" controls data-gkill-attachment="` + key + `" title="` + name + `"></video>`)
		return
	}
	r.sb.WriteString(`<img style="` + attachmentImageStyle + `" data-gkill-attachment="` + key + `" alt="` + name + `">`)
}
