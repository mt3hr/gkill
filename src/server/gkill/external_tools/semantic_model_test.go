package external_tools

// 意味検索のモデルを入れる・探す・消す処理のテスト。
//
// 配布元へはつながない。semantic/testdata/tiny（重みが乱数の小さなモデル）をモックの配布サーバからダウンロードさせる。
// 動くかの確認（verifyTool）は本物を使うので、読めないモデルを入れないことまで確かめられる。

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// publishModel は、モックの配布サーバに小さなモデルを置き、その表を返す。
func (s *fakeSite) publishModel(t *testing.T, version string) distribution {
	t.Helper()
	dist := distribution{Version: version, Origin: "https://example.invalid"}
	for _, fileName := range semantic.FileNames {
		content, err := os.ReadFile(filepath.Join("..", "semantic", "testdata", "tiny", fileName))
		if err != nil {
			t.Fatal(err)
		}
		path := "/" + version + "/" + fileName
		s.serve(path, content)
		sum := sha256.Sum256(content)
		dist.Archives = append(dist.Archives, archive{
			URL: s.server.URL + path, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:]), SaveAs: fileName,
		})
	}
	return dist
}

func newTestModelInstaller(t *testing.T, site *fakeSite, dist distribution) *installer {
	t.Helper()
	i, _ := newTestInstaller(t, site, distribution{})
	i.distributions[PackageSemantic] = map[string]distribution{anyPlatform: dist}
	i.verify = verifyTool
	return i
}

// 入れると、その場で（再起動なしに）見つかって計算できる。2回目は通信せず、消すと何も残らない。
func TestInstallSemanticModel(t *testing.T) {
	site := newFakeSite(t)
	i := newTestModelInstaller(t, site, site.publishModel(t, "tiny@1"))
	if status := i.status(PackageSemantic); !status.Installable || status.Installed || status.Source != SourceNone || status.DownloadBytes == 0 {
		t.Errorf("入れる前の status = %+v", status)
	}
	if err := i.install(t.Context(), PackageSemantic, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	model, ok := LookupSemanticModel()
	if !ok || model.Version != "tiny@1" || !strings.HasPrefix(model.Dir, filepath.Join(i.toolsDir, PackageSemantic)) {
		t.Fatalf("入れたモデルが見つからない: %+v %v", model, ok)
	}
	entries, err := os.ReadDir(model.Dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
		// download は 0600 で作る。サーバを別の利用者で動かしていると読めない
		if info, err := entry.Info(); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o644) {
			t.Errorf("%s: 読めない利用者がいる: %v %v", entry.Name(), info.Mode(), err)
		}
	}
	if want := slices.Sorted(slices.Values(semantic.FileNames)); !slices.Equal(names, want) {
		t.Errorf("置いたもの = %v, want %v", names, want)
	}
	if status := i.status(PackageSemantic); !status.Installed || status.Source != SourceGkill || status.Version != "tiny@1" || status.UpdateAvailable || status.Path != model.Dir {
		t.Errorf("status = %+v", status)
	}

	requests := site.requestCount()
	if err := i.install(t.Context(), PackageSemantic, InstallOptions{IgnorePath: true}); err != nil || site.requestCount() != requests {
		t.Errorf("2回目: err=%v 通信 %d 回", err, site.requestCount()-requests)
	}

	if err := i.remove(PackageSemantic); err != nil {
		t.Fatal(err)
	}
	if _, ok := LookupSemanticModel(); ok {
		t.Error("消したのに見つかる")
	}
	assertNoToolsDir(t, i)
}

// 途中のファイルがダウンロードできなければ、今までのモデルを残す（ファイルの揃っていない新しいバージョンへ切り替えない）。
func TestInstallSemanticModelKeepsCurrentVersionOnFailure(t *testing.T) {
	site := newFakeSite(t)
	i := newTestModelInstaller(t, site, site.publishModel(t, "tiny@1"))
	if err := i.install(t.Context(), PackageSemantic, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	current, _ := LookupSemanticModel()

	next := site.publishModel(t, "tiny@2")
	for index := range next.Archives {
		if next.Archives[index].SaveAs == semantic.WeightsFileName {
			next.Archives[index].SHA256 = strings.Repeat("0", 64) // 中身が同じだと、取らずに今のものを使い回す
		}
	}
	site.handle("/tiny@2/"+semantic.WeightsFileName, http.NotFound)
	i.distributions[PackageSemantic][anyPlatform] = next
	if status := i.status(PackageSemantic); !status.UpdateAvailable {
		t.Errorf("新しいバージョンがあると出ていない: %+v", status)
	}
	err := i.install(t.Context(), PackageSemantic, InstallOptions{})
	if err == nil || !strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "ffmpeg") {
		t.Errorf("理由が違う: %v", err)
	}
	if got, ok := LookupSemanticModel(); !ok || got != current {
		t.Errorf("今までのモデルが使われなくなっている: %+v %v", got, ok)
	}
	if entries, err := os.ReadDir(i.packageDir(PackageSemantic)); err != nil || len(entries) != 2 { // インストール記録と今までのバージョン
		t.Errorf("途中のファイルが残っている: %v %v", entries, err)
	}
}

// 読み込めない内容のものは、ハッシュが一致しても入れない。
func TestInstallRejectsUnreadableSemanticModel(t *testing.T) {
	site := newFakeSite(t)
	dist := site.publishModel(t, "tiny@1")
	for index := range dist.Archives {
		if dist.Archives[index].SaveAs == semantic.ConfigFileName {
			content := []byte(`{"model_type": "unknown"}`)
			sum := sha256.Sum256(content)
			site.serve("/tiny@1/"+semantic.ConfigFileName, content)
			dist.Archives[index].Size, dist.Archives[index].SHA256 = int64(len(content)), hex.EncodeToString(sum[:])
		}
	}
	i := newTestModelInstaller(t, site, dist)
	if err := i.install(t.Context(), PackageSemantic, InstallOptions{}); err == nil || !strings.Contains(err.Error(), "この端末で動きません") {
		t.Errorf("読めないモデルを入れている: %v", err)
	}
	assertNoToolsDir(t, i)
}

// Termux でも、モデルは pkg ではなく配布元から取る（パッケージが無い）。
func TestInstallSemanticModelOnTermuxDownloads(t *testing.T) {
	site := newFakeSite(t)
	i := newTestModelInstaller(t, site, site.publishModel(t, "tiny@1"))
	i.platform = "android/arm64"
	i.termuxPkg = "/data/data/com.termux/files/usr/bin/pkg"
	if status := i.status(PackageSemantic); !status.Installable || status.DownloadBytes == 0 {
		t.Errorf("status = %+v", status)
	}
	if err := i.install(t.Context(), PackageSemantic, InstallOptions{}); err != nil {
		t.Fatal(err) // runCommand は必ず失敗するので、pkg を呼んでもここで失敗する
	}
}

// インストール記録が保存先の外を指していたり、ファイルが足りなかったりしたら、使わない。
func TestLookupSemanticModelIgnoresUntrustworthyRecord(t *testing.T) {
	site := newFakeSite(t)
	i := newTestModelInstaller(t, site, site.publishModel(t, "tiny@1"))
	if err := i.install(t.Context(), PackageSemantic, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	model, _ := LookupSemanticModel()
	recordPath := filepath.Join(i.packageDir(PackageSemantic), installRecordFileName)
	original, err := os.ReadFile(recordPath)
	if err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"不正な JSON": `{"version":`,
		"上のフォルダー":  `{"source":"gkill","version":"tiny@1","dir":".."}`,
		"バージョンが無い": `{"source":"gkill","dir":"` + filepath.Base(model.Dir) + `"}`,
	} {
		if err := os.WriteFile(recordPath, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, ok := LookupSemanticModel(); ok {
			t.Errorf("%s: 使ってはいけないものが見つかった: %+v", name, got)
		}
	}
	if err := os.WriteFile(recordPath, original, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(model.Dir, semantic.TokenizerFileName)); err != nil {
		t.Fatal(err)
	}
	if _, ok := LookupSemanticModel(); ok {
		t.Error("ファイルが足りないのに見つかった")
	}
	// もう一度実行すると入れ直す
	if err := i.install(t.Context(), PackageSemantic, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, ok := LookupSemanticModel(); !ok {
		t.Error("入れ直しても見つからない")
	}
}

// 配布物の表の形。コミットで固定していない URL は、ファイルが差し替わった日からハッシュが一致せずインストールできなくなる。
func TestSemanticDistributionIsWellFormed(t *testing.T) {
	if len(distributionsOfPackages) != len(PackageNames) {
		t.Errorf("install_tools が扱うもの %v と、配布物の表がずれている", PackageNames)
	}
	sha256Pattern := regexp.MustCompile(`^[0-9a-f]{64}$`)
	commitPattern := regexp.MustCompile(`/resolve/([0-9a-f]{40})/`)
	fileNames := []string{}
	for _, a := range semanticDistribution.Archives {
		commit := commitPattern.FindStringSubmatch(a.URL)
		if commit == nil || !strings.HasPrefix(a.URL, semanticDistribution.Origin+"/resolve/") || !strings.HasSuffix(a.URL, "/"+a.SaveAs) {
			t.Errorf("コミットで固定した URL でない: %s", a.URL)
		} else if !strings.HasSuffix(semanticDistribution.Version, "@"+commit[1][:8]) {
			t.Errorf("バージョンの名前 %s と、取ってくるコミット %s が一致していない", semanticDistribution.Version, commit[1])
		}
		if !sha256Pattern.MatchString(a.SHA256) || a.Size <= 0 || len(a.Files) != 0 {
			t.Errorf("比較する値が無い: %+v", a)
		}
		fileNames = append(fileNames, a.SaveAs)
	}
	slices.Sort(fileNames)
	if want := slices.Sorted(slices.Values(semantic.FileNames)); !slices.Equal(fileNames, want) {
		t.Errorf("取ってくるファイル = %v, want %v", fileNames, want)
	}
}
