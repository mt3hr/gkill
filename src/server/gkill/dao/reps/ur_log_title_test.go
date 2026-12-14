package reps

// getTitle の回帰テスト。
//
// <title> だけを見ていたころは、<title> が空（JavaScript で後から書き込むページ）や
// <title> の無いページで、ブックマークのタイトルが空のまま登録されていた。
// また本文の SVG の <title> まで全部つないでいたので、アイコンの名前がタイトルの後ろに連なっていた。

import "testing"

func TestGetTitle(t *testing.T) {
	cases := []struct {
		name string
		html string
		want string
	}{
		{
			name: "title要素があればそれを使う",
			html: `<html><head><title> ページの題名 </title><meta property="og:title" content="共有用の題名"></head></html>`,
			want: "ページの題名",
		},
		{
			name: "title要素が空ならog:titleを使う",
			html: `<html><head><title></title><meta property="og:title" content="共有用の題名"></head></html>`,
			want: "共有用の題名",
		},
		{
			name: "title要素が無ければog:titleを使う",
			html: `<html><head><meta property="og:title" content="共有用の題名"></head></html>`,
			want: "共有用の題名",
		},
		{
			name: "og:titleも無ければtwitter:titleを使う",
			html: `<html><head><meta name="twitter:title" content="カード用の題名"></head></html>`,
			want: "カード用の題名",
		},
		{
			name: "本文のSVGのtitleはつながない",
			html: `<html><head><title>ページの題名</title></head><body><svg><title>アイコン</title></svg></body></html>`,
			want: "ページの題名",
		},
		{
			name: "どれも無ければ空",
			html: `<html><head></head><body>本文</body></html>`,
			want: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := getTitle([]byte(c.html))
			if err != nil {
				t.Fatalf("getTitle がエラーを返した: %v", err)
			}
			if got != c.want {
				t.Errorf("getTitle = %q, want %q", got, c.want)
			}
		})
	}
}
