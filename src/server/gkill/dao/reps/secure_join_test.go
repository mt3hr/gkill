package reps

import (
	"os"
	"path/filepath"
	"testing"
)

// SecureJoin は「rootDir の真下」だけを許可する。
// rootDir 自身を返してしまうと、呼び出し元（アップロードの保存先・サムネ/動画の配信元・
// ZIP の展開先・ローカルキャッシュDBのパス）がディレクトリをファイルとして扱うことになる。
//
// 「rootDir 自身も許可」だった頃は、CodeQL の go/path-injection が
// その分岐（full == root）をバリアとして認識できず、
// handle_upload_files.go の3箇所が実際には安全なのにアラートになっていた。
func TestSecureJoin(t *testing.T) {
	root := filepath.Clean(filepath.Join(os.TempDir(), "gkill_secure_join_root"))
	sep := string(os.PathSeparator)

	t.Run("真下のパスは許可する", func(t *testing.T) {
		for _, rel := range []string{"a.txt", "sub/a.txt", "sub/../a.txt", "./a.txt"} {
			got, ok := SecureJoin(root, rel)
			if !ok {
				t.Errorf("rel=%q: ok=false になった。真下のパスは許可されるべき", rel)
				continue
			}
			if !filepath.IsAbs(got) && filepath.IsAbs(root) {
				t.Errorf("rel=%q: 絶対パスが返るべき: got=%q", rel, got)
			}
			if got == root {
				t.Errorf("rel=%q: root 自身が返った: got=%q", rel, got)
			}
		}
	})

	t.Run("root の外へ出るパスは拒否する", func(t *testing.T) {
		for _, rel := range []string{"..", "../a.txt", "../../etc/passwd", "sub/../../a.txt"} {
			got, ok := SecureJoin(root, rel)
			if ok {
				t.Errorf("rel=%q: ok=true になった。root の外なので拒否されるべき: got=%q", rel, got)
			}
			if got != "" {
				t.Errorf("rel=%q: 拒否時は空文字を返すべき: got=%q", rel, got)
			}
		}
	})

	// ここが今回の変更点。root 自身を指す rel は ok=false になる。
	t.Run("root 自身を指すパスは拒否する", func(t *testing.T) {
		for _, rel := range []string{"", ".", "./", "sub/..", "." + sep} {
			got, ok := SecureJoin(root, rel)
			if ok {
				t.Errorf("rel=%q: ok=true になった。root 自身は許可されるべきでない: got=%q", rel, got)
			}
			if got != "" {
				t.Errorf("rel=%q: 拒否時は空文字を返すべき: got=%q", rel, got)
			}
		}
	})

	t.Run("root と同じ階層にあって名前が前方一致するディレクトリは拒否する", func(t *testing.T) {
		// root="/tmp/x" のとき "/tmp/xy" を許してしまわないこと。
		// 区切り文字込みで前方一致を見ているので通らない。
		sibling := root + "_sibling"
		got, ok := SecureJoin(root, filepath.Join("..", filepath.Base(sibling)))
		if ok {
			t.Errorf("同じ階層の別ディレクトリが許可された: got=%q", got)
		}
	})

	t.Run("ドライブの直下や / でも、真下のパスは許可する", func(t *testing.T) {
		volumeRoot := filepath.VolumeName(root) + sep
		for rel, want := range map[string]string{"a.txt": volumeRoot + "a.txt", "sub/a.txt": volumeRoot + "sub" + sep + "a.txt"} {
			if got, ok := SecureJoin(volumeRoot, rel); !ok || got != want {
				t.Errorf("rel=%q: got=%q ok=%v, want %q", rel, got, ok, want)
			}
		}
		for _, rel := range []string{"", ".", "..", "sub/.."} {
			if got, ok := SecureJoin(volumeRoot, rel); ok {
				t.Errorf("rel=%q: root 自身が許可された: got=%q", rel, got)
			}
		}
	})

	// 設定に D:\ と書いた rep のフォルダは、読み込むときに末尾の区切りが消えて「D:.」（D ドライブの現在のフォルダ）になる
	t.Run("現在のフォルダを指す root でも、真下のパスは許可する", func(t *testing.T) {
		currentDir := filepath.VolumeName(root) + "."
		currentDirAbs, err := filepath.Abs(currentDir)
		if err != nil {
			t.Fatal(err)
		}
		for _, rel := range []string{"a.txt", "sub/a.txt", "sub/../a.txt"} {
			if got, ok := SecureJoin(currentDir, rel); !ok || got != filepath.Join(currentDirAbs, rel) {
				t.Errorf("rel=%q: got=%q ok=%v, want %q", rel, got, ok, filepath.Join(currentDirAbs, rel))
			}
		}
		for _, rel := range []string{"", ".", "..", "../a.txt", "sub/../../a.txt"} {
			if got, ok := SecureJoin(currentDir, rel); ok {
				t.Errorf("rel=%q: root の真下でないパスが許可された: got=%q", rel, got)
			}
		}
	})
}
