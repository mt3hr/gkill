package external_tools

// 編集前に読む: .claude/skills/gkill-cli-ops/SKILL.md
//
// all で入れる・飛ばす・消すことと、vips、画像用のモデルの入れ方のテスト（ADR-1009）。配布元へはつながない。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// publishFile は、モックの配布サーバにファイルを1つ置き、その表を返す。
func (s *fakeSite) publishFile(path string, content []byte) archive {
	s.serve(path, content)
	sum := sha256.Sum256(content)
	return archive{URL: s.server.URL + path, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}
}

// publishVIPS は、本物と同じ形（1つのフォルダーに実行ファイルと部品、その上にライセンス文）の vips を置く。
func (s *fakeSite) publishVIPS(t *testing.T) distribution {
	t.Helper()
	a := s.publishFile("/vips.zip", makeZip(t, map[string]string{
		"vips-dev/bin/" + exeName("vips"):       "fake vips",
		"vips-dev/bin/" + exeName("vipsheader"): "not extracted",
		"vips-dev/bin/libvips-42.dll":           "library",
		"vips-dev/bin/modules/vips-magick.dll":  "not extracted",
		"vips-dev/include/vips.h":               "not extracted",
		"vips-dev/LICENSE":                      "license",
	}))
	a.Folder = &archiveFolder{Path: "vips-dev/bin", Wanted: regexp.MustCompile(`^(vips(\.exe)?|[A-Za-z0-9_-]+\.dll)$`), Tool: VIPS, ToolFile: exeName("vips")}
	a.Files = []archiveFile{{Entry: "vips-dev/LICENSE", Name: "LICENSE"}}
	return distribution{Version: "8.0", Origin: "https://example.invalid", Archives: []archive{a}}
}

// publishImageModel は、画像用のモデルと、engine という名前のエンジンの組を置く。
func (s *fakeSite) publishImageModel(t *testing.T, engine string) distribution {
	t.Helper()
	program := s.publishFile("/"+engine+".zip", makeZip(t, map[string]string{exeName(LlamaServer): engine}))
	program.Folder = &archiveFolder{Wanted: regexp.MustCompile(`^llama-server(\.exe)?$`), Tool: LlamaServer, ToolFile: exeName(LlamaServer)}
	model := s.publishFile("/model.gguf", []byte("the model"))
	model.SaveAs = semanticImageModelFile
	projector := s.publishFile("/projector.gguf", []byte("the projector"))
	projector.SaveAs = semanticImageProjectorFile
	return distribution{Version: "model@1" + engineVersionSeparator + engine, Archives: []archive{program, model, projector}}
}

// newTestInstallerOfAll は、扱うもの全部を入れられる installer を作る。
func newTestInstallerOfAll(t *testing.T, site *fakeSite) (*installer, func() string) {
	t.Helper()
	i, out := newTestInstaller(t, site, site.publish(t, "9.1"))
	i.distributions[PackageVIPS] = map[string]distribution{"test/arch": site.publishVIPS(t)}
	i.distributions[PackageSemantic] = map[string]distribution{anyPlatform: site.publishModel(t, "tiny@1")}
	i.distributions[PackageSemanticImage] = map[string]distribution{"test/arch": site.publishImageModel(t, "engine1")}
	return i, out.String
}

func mustParse(t *testing.T, args ...string) Selection {
	t.Helper()
	selection, err := ParsePackageNames(args)
	if err != nil {
		t.Fatal(err)
	}
	return selection
}

// all で全部入り、2回目は通信せず、--remove で何も残らない。
func TestInstallAllAndRemoveAll(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstallerOfAll(t, site)
	if err := i.installSelected(t.Context(), mustParse(t), InstallOptions{}); err != nil {
		t.Fatalf("%v\n%s", err, out())
	}
	for _, name := range PackageNames {
		if status := i.status(name); !status.Installed || status.Source != SourceGkill || status.UpdateAvailable {
			t.Errorf("status = %+v", status)
		}
	}
	requests := site.requestCount()
	if err := i.installSelected(t.Context(), mustParse(t, "all"), InstallOptions{IgnorePath: true}); err != nil || site.requestCount() != requests {
		t.Errorf("2回目: err=%v 通信 %d 回", err, site.requestCount()-requests)
	}

	// 消すときは、この環境で入れられるかを見ない（前の gkill が入れたものも残さない）
	i.distributions = map[string]map[string]distribution{}
	if err := i.each(mustParse(t, "all").Names, i.remove); err != nil {
		t.Fatal(err)
	}
	assertNoToolsDir(t, i)
}

// この環境に配布物が無いもの・glibc が古くて動かないものは、all なら理由を出して飛ばし、名前で指定したときは失敗にする。
func TestInstallAllSkipsUnsupported(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstallerOfAll(t, site)
	i.platform = "linux/amd64"
	i.glibcVersion = func() string { return "2.31" }
	ffmpeg := i.distributions[PackageFFMPEG]["test/arch"]
	image := i.distributions[PackageSemanticImage]["test/arch"]
	image.MinGlibc = "2.34"
	i.distributions[PackageFFMPEG]["linux/amd64"] = ffmpeg
	i.distributions[PackageSemanticImage]["linux/amd64"] = image

	for _, args := range [][]string{nil, {"all"}} {
		if err := i.installSelected(t.Context(), mustParse(t, args...), InstallOptions{}); err != nil {
			t.Fatalf("%v: 入れられないものがあるだけで失敗している: %v", args, err)
		}
	}
	for _, want := range []string{"vips: 飛ばしました", "sudo apt install libvips-tools", "semantic_image: 飛ばしました", "2.31"} {
		if !strings.Contains(out(), want) {
			t.Errorf("%q が出ていない:\n%s", want, out())
		}
	}
	for _, name := range []string{PackageFFMPEG, PackageSemantic} {
		if !i.status(name).Installed {
			t.Errorf("%s まで入っていない", name)
		}
	}
	for _, args := range [][]string{{"vips"}, {"semantic_image"}, {"all", "vips"}} {
		if err := i.installSelected(t.Context(), mustParse(t, args...), InstallOptions{}); err == nil {
			t.Errorf("%v: 名前で指定したのに、入らないまま成功している", args)
		}
	}
}

// ダウンロードの失敗・ハッシュの不一致・動かないものは、all でも失敗にする。残りは続ける。
func TestInstallAllFailsWhenInstallationFails(t *testing.T) {
	for name, breakIt := range map[string]func(i *installer, site *fakeSite){
		"ダウンロードの失敗": func(_ *installer, site *fakeSite) { site.handle("/vips.zip", http.NotFound) },
		"ハッシュの不一致": func(i *installer, _ *fakeSite) {
			i.distributions[PackageVIPS]["test/arch"].Archives[0].SHA256 = strings.Repeat("0", 64)
		},
		"動かない": func(i *installer, _ *fakeSite) {
			i.verify = func(_ context.Context, tool string, _ string) error {
				if tool == VIPS {
					return errors.New("exec format error")
				}
				return nil
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			site := newFakeSite(t)
			i, out := newTestInstallerOfAll(t, site)
			breakIt(i, site)
			err := i.installSelected(t.Context(), mustParse(t, "all"), InstallOptions{})
			if err == nil || !strings.HasPrefix(err.Error(), "vips: ") || strings.Contains(out(), "飛ばしました") {
				t.Errorf("失敗が伝わっていない: %v\n%s", err, out())
			}
			for _, name := range PackageNames {
				if installed := i.status(name).Installed; installed != (name != PackageVIPS) {
					t.Errorf("%s: installed = %v", name, installed)
				}
			}
		})
	}
}

// vips は、install_tools が入れたもの → PATH の順に探す。実行ファイルと一緒に部品も置く。
func TestInstallVIPSTakesPriorityOverPath(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstallerOfAll(t, site)
	dir := putToolsOnPath(t, VIPS)
	onPath := filepath.Join(dir, exeName(VIPS))
	if err := i.install(t.Context(), PackageVIPS, InstallOptions{}); err != nil || site.requestCount() != 0 {
		t.Fatalf("PATH にあるのに取りに行っている: %v", err)
	}
	if tool := mustLookup(t, VIPS); tool.Path != onPath || tool.Source != SourceSystem {
		t.Errorf("PATH の vips = %+v", tool)
	}
	if err := i.install(t.Context(), PackageVIPS, InstallOptions{IgnorePath: true}); err != nil {
		t.Fatal(err)
	}
	tool := mustLookup(t, VIPS)
	if tool.Source != SourceGkill || !strings.HasPrefix(tool.Path, i.packageDir(PackageVIPS)) || tool.InstalledAt.IsZero() {
		t.Fatalf("入れた vips が優先されていない: %+v", tool)
	}
	entries, err := os.ReadDir(filepath.Dir(tool.Path))
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if want := []string{"LICENSE", "libvips-42.dll", exeName(VIPS)}; !slices.Equal(names, want) {
		t.Errorf("置いたもの = %v, want %v", names, want)
	}
	if err := i.remove(PackageVIPS); err != nil {
		t.Fatal(err)
	}
	if tool := mustLookup(t, VIPS); tool.Path != onPath {
		t.Errorf("消した後に PATH のものへ戻っていない: %+v", tool)
	}
}

// Termux の vips は libvips というパッケージに入っている。名前が違うので、入れるときも消すときの案内もそちらを使う。
func TestInstallVIPSOnTermuxUsesPkg(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstaller(t, site, distribution{})
	i.platform, i.termuxPkg = "android/arm", "/data/data/com.termux/files/usr/bin/pkg"
	commands := []string{}
	i.runCommand = func(_ context.Context, _ io.Writer, name string, args ...string) error {
		commands = append(commands, strings.Join(append([]string{name}, args...), " "))
		putToolsOnPath(t, VIPS)
		return nil
	}
	if err := i.installSelected(t.Context(), mustParse(t, "vips"), InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{i.termuxPkg + " install -y libvips"}; !slices.Equal(commands, want) || site.requestCount() != 0 {
		t.Errorf("実行したもの = %v, want %v", commands, want)
	}
	if err := i.remove(PackageVIPS); err != nil || !strings.Contains(out.String(), "pkg uninstall libvips") {
		t.Errorf("パッケージを残したことが伝わっていない: %v\n%s", err, out)
	}

	// 入れたのに動かないときは、pkg upgrade を案内する（ほかのパッケージが古いままだと起きる）
	i.verify = func(context.Context, string, string) error { return errors.New("cannot locate symbol") }
	t.Setenv("PATH", t.TempDir())
	if err := i.installSelected(t.Context(), mustParse(t, "all"), InstallOptions{}); err == nil || !strings.Contains(err.Error(), "pkg upgrade") {
		t.Errorf("案内が出ていない: %v", err)
	}
}

// Termux では、GPU で計算する部品も pkg で入れ、使える GPU を知らせる。
// vulkan-loader-android は入れない（ffmpeg と一緒に入る vulkan-loader-generic が消える）。
func TestInstallGPUPartOnTermux(t *testing.T) {
	const command = "install -y llama-cpp-backend-vulkan"
	gpu := []semantic_engine.Device{{ID: "Vulkan0", Name: "Phone GPU"}}
	for name, c := range map[string]struct {
		hasBackend bool
		installErr error
		devices    []semantic_engine.Device
		listErr    error
		want       []string
		wantOut    string
	}{
		"GPU がある":     {false, nil, gpu, nil, []string{command}, "Phone GPU"},
		"GPU が見えない":   {false, nil, nil, nil, []string{command}, "使える GPU が見つからない"},
		"部品がもうある":     {true, nil, gpu, nil, nil, "Phone GPU"},
		"入れられなくても続ける": {false, errors.New("no network"), nil, nil, []string{command}, "入れられなかったので、CPU で計算します"},
		"調べるだけで止まる":   {false, nil, nil, errors.New("crashed"), []string{command}, "GPU を調べられなかった"},
	} {
		site := newFakeSite(t)
		i, out := newTestInstallerOfAll(t, site)
		dist := site.publishImageModel(t, "unused")
		dist.Archives = dist.Archives[1:] // Termux で取るのはモデルだけ
		i.platform, i.distributions[PackageSemanticImage] = "android/arm64", map[string]distribution{termuxPlatform: dist}
		prefix := t.TempDir()
		i.termuxPkg = filepath.Join(prefix, "bin", "pkg")
		putToolsOnPath(t, LlamaServer)
		if c.hasBackend {
			if err := os.MkdirAll(filepath.Join(prefix, "lib"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(prefix, "lib", "libggml-vulkan.so"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		commands := []string{}
		i.runCommand = func(_ context.Context, _ io.Writer, _ string, args ...string) error {
			commands = append(commands, strings.Join(args, " "))
			return c.installErr
		}
		i.listGPUs = func(context.Context, SemanticImageModel) ([]semantic_engine.Device, error) {
			return c.devices, c.listErr
		}

		// 2回目は、モデルを前に入れてあった端末と同じ。足りない部品だけを入れ、モデルは取り直さない
		for n := range 2 {
			commands = nil
			before, requests := len(out()), site.requestCount()
			if err := i.install(t.Context(), PackageSemanticImage, InstallOptions{}); err != nil {
				t.Errorf("%s: GPU のせいで失敗している: %v", name, err)
			}
			if printed := out()[before:]; !slices.Equal(commands, c.want) || !strings.Contains(printed, c.wantOut) {
				t.Errorf("%s: %d回目に実行したもの = %q, want %q\n%s", name, n+1, commands, c.want, printed)
			}
			if n == 1 && site.requestCount() != requests {
				t.Errorf("%s: モデルを取り直している", name)
			}
		}
	}
}

// どの環境でも、入れたプログラムで使える GPU を知らせる。見つからなければ、次にすることを出す。GPU のことでインストールは失敗しない。
func TestInstallReportsGPU(t *testing.T) {
	gpu := []semantic_engine.Device{{ID: "Vulkan0", Name: "Test GPU"}}
	for name, c := range map[string]struct {
		platform  string
		devices   []semantic_engine.Device
		listErr   error
		hasDevice bool
		want      string
		notWant   string
	}{
		"Windows":         {"windows/amd64", gpu, nil, false, "GPU が見つかりました（Test GPU）", "見つからない"},
		"Windows で見つからない": {"windows/amd64", nil, nil, false, "GPU のドライバーを新しくしてください", "libvulkan1"},
		"Linux":           {"linux/arm64", gpu, nil, true, "GPU が見つかりました（Test GPU）", "見つからない"},
		"Linux で部品が足りない":  {"linux/amd64", nil, nil, true, "libvulkan1", "ドライバーを新しく"},
		"Linux で GPU が無い": {"linux/amd64", nil, nil, false, "使える GPU が見つからない", "libvulkan1"},
		"調べるだけで止まる":       {"linux/amd64", nil, errors.New("crashed"), true, "GPU を調べられなかった", "libvulkan1"},
	} {
		site := newFakeSite(t)
		i, out := newTestInstallerOfAll(t, site)
		i.platform = c.platform
		i.distributions[PackageSemanticImage] = map[string]distribution{c.platform: site.publishImageModel(t, "engine1")}
		i.listGPUs = func(context.Context, SemanticImageModel) ([]semantic_engine.Device, error) {
			return c.devices, c.listErr
		}
		i.hasGPUDevice = func() bool { return c.hasDevice }
		for n := range 2 { // 2回目は、もう入っているとき
			before := len(out())
			if err := i.install(t.Context(), PackageSemanticImage, InstallOptions{}); err != nil {
				t.Errorf("%s: %v", name, err)
			}
			if printed := out()[before:]; !strings.Contains(printed, c.want) || strings.Contains(printed, c.notWant) {
				t.Errorf("%s: %d回目\n%s", name, n+1, printed)
			}
		}
	}
}

// 配布物が無い環境と glibc の古い Linux では、利用者が PATH に用意した llama-server を使い、モデルだけを取る。
func TestInstallUsesLlamaServerInPath(t *testing.T) {
	for name, c := range map[string]struct {
		platform, glibc string
		isTermux        bool
	}{
		"32ビットの ARM":      {"linux/arm", "", false},
		"glibc の古い Linux": {"linux/amd64", "2.31", false},
		"32ビットの Termux":   {"android/arm", "", true},
		"配布物の無い OS":       {"darwin/arm64", "", false},
	} {
		t.Run(name, func(t *testing.T) {
			site := newFakeSite(t)
			i, out := newTestInstallerOfAll(t, site)
			official := site.publishImageModel(t, "engine1")
			official.MinGlibc = "2.34"
			modelOnly := official
			modelOnly.Version, modelOnly.Archives, modelOnly.MinGlibc = "model@1", official.Archives[1:], ""
			i.platform, i.glibcVersion = c.platform, func() string { return c.glibc }
			i.distributions[PackageSemanticImage] = map[string]distribution{termuxPlatform: modelOnly, "linux/amd64": official}
			if c.isTermux {
				i.termuxPkg = filepath.Join(t.TempDir(), "bin", "pkg") // runCommand は失敗するので、pkg を呼ばないことも確かめている
			}

			// 用意していなければ、取りに行かずに、用意する方法を案内する
			err := i.installSelected(t.Context(), mustParse(t, PackageSemanticImage), InstallOptions{})
			if err == nil || !strings.Contains(err.Error(), "PATH に置く") || i.status(PackageSemanticImage).Installable {
				t.Errorf("err = %v, status = %+v", err, i.status(PackageSemanticImage))
			}

			// 動かないものなら、モデルを取る前に終わる
			putToolsOnPath(t, LlamaServer)
			verified := []string{}
			i.verify = func(_ context.Context, tool string, _ string) error {
				verified = append(verified, tool)
				return errors.New("exec format error")
			}
			if err := i.install(t.Context(), PackageSemanticImage, InstallOptions{}); err == nil || !strings.Contains(err.Error(), "PATH にある llama-server") {
				t.Errorf("err = %v", err)
			}
			if site.requestCount() != 0 || !slices.Equal(verified, []string{LlamaServer}) {
				t.Errorf("動かないのに %d 回取りに行った。確かめたもの = %v", site.requestCount(), verified)
			}

			i.verify = func(context.Context, string, string) error { return nil }
			if err := i.install(t.Context(), PackageSemanticImage, InstallOptions{}); err != nil {
				t.Fatalf("%v\n%s", err, out())
			}
			model, ok := LookupSemanticImageModel()
			if !ok || strings.HasPrefix(model.Program, i.toolsDir) || site.requestCount() != 2 {
				t.Errorf("model = %+v, %t、取った回数 = %d", model, ok, site.requestCount())
			}
			if status := i.status(PackageSemanticImage); !status.Installed || status.UpdateAvailable {
				t.Errorf("status = %+v", status)
			}
		})
	}
}

// 配布物が動く環境では、PATH に別の llama-server があっても、配布物のほうを入れる。
func TestInstallPrefersOfficialLlamaServer(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstallerOfAll(t, site)
	i.distributions[PackageSemanticImage][termuxPlatform] = distribution{Version: "model@1"}
	putToolsOnPath(t, LlamaServer)
	if err := i.install(t.Context(), PackageSemanticImage, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if model, ok := LookupSemanticImageModel(); !ok || !strings.HasPrefix(model.Program, i.toolsDir) {
		t.Errorf("model = %+v, %t", model, ok)
	}
}

// install_tools all でも、GPU で計算する部品まで入る（名前で指定しなくてよい）。
func TestInstallAllIncludesGPUPartOnTermux(t *testing.T) {
	selection, err := ParsePackageNames([]string{"all"})
	if err != nil {
		t.Fatal(err)
	}
	site := newFakeSite(t)
	i, out := newTestInstallerOfAll(t, site)
	dist := site.publishImageModel(t, "unused")
	dist.Archives = dist.Archives[1:] // Termux で取るのはモデルだけ
	i.platform, i.distributions[PackageSemanticImage] = "android/arm64", map[string]distribution{termuxPlatform: dist}
	i.termuxPkg = filepath.Join(t.TempDir(), "bin", "pkg")
	putToolsOnPath(t, FFMPEG, FFPROBE, VIPS, LlamaServer)
	commands := []string{}
	i.runCommand = func(_ context.Context, _ io.Writer, _ string, args ...string) error {
		commands = append(commands, strings.Join(args, " "))
		return nil
	}
	i.listGPUs = func(context.Context, SemanticImageModel) ([]semantic_engine.Device, error) { return nil, nil }
	if err := i.installSelected(t.Context(), selection, InstallOptions{}); err != nil {
		t.Fatalf("%v\n%s", err, out())
	}
	if want := []string{"install -y llama-cpp-backend-vulkan"}; !slices.Equal(commands, want) {
		t.Errorf("実行したもの = %q, want %q\n%s", commands, want, out())
	}
}

// エンジンだけが新しくなったときは、入っているモデルを使い回す。中身が違っていたら取り直す。
func TestInstallReusesModelWhenOnlyEngineChanges(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstallerOfAll(t, site)
	if err := i.install(t.Context(), PackageSemanticImage, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	before, _ := LookupSemanticImageModel()

	next := site.publishImageModel(t, "engine2")
	i.distributions[PackageSemanticImage]["test/arch"] = next
	if status := i.status(PackageSemanticImage); !status.UpdateAvailable || status.DownloadBytes != next.Archives[0].Size {
		t.Errorf("取る大きさが、エンジンの分だけになっていない: %+v", status)
	}
	requests := site.requestCount()
	if err := i.install(t.Context(), PackageSemanticImage, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := site.requestCount() - requests; got != 1 {
		t.Errorf("取りに行った回数 = %d, want 1（エンジンだけ）", got)
	}
	after, ok := LookupSemanticImageModel()
	if !ok || after.Dir == before.Dir || after.Version != before.Version {
		t.Errorf("エンジンが替わっていないか、作ったデータのバージョンが変わっている: %+v → %+v", before, after)
	}
	// 前のバージョンのフォルダーは後で消える。消しても、使い回したファイルは残る
	if err := os.RemoveAll(before.Dir); err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(filepath.Join(after.Dir, semanticImageModelFile)); err != nil || string(content) != "the model" {
		t.Errorf("使い回したモデルが読めない: %q %v", content, err)
	}

	// 大きさは同じで中身だけが違うものは、使わずに取り直す
	if err := os.WriteFile(filepath.Join(after.Dir, semanticImageModelFile), []byte("THE MODEL"), 0o644); err != nil {
		t.Fatal(err)
	}
	i.distributions[PackageSemanticImage]["test/arch"] = site.publishImageModel(t, "engine3")
	requests = site.requestCount()
	if err := i.install(t.Context(), PackageSemanticImage, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := site.requestCount() - requests; got != 2 {
		t.Errorf("取りに行った回数 = %d, want 2（エンジンと、中身の違うモデル）", got)
	}
	repaired, _ := LookupSemanticImageModel()
	if content, err := os.ReadFile(filepath.Join(repaired.Dir, semanticImageModelFile)); err != nil || string(content) != "the model" {
		t.Errorf("違う中身のまま使っている: %q %v", content, err)
	}
}

// 画像用のモデルの配布物の表。取り出す部品の名前は環境で違い、CPU の部品が1つも無いと、入れた後の確認で初めて失敗する
// （約 900 MB をダウンロードした後になる）。名前は b13505 の配布物の中身から取った。
func TestSemanticImageDistributionsAreWellFormed(t *testing.T) {
	platforms := map[string]struct {
		glibc      string
		files      []string
		unexpected []string
	}{
		"windows/amd64": {"", []string{"llama-server.exe", "llama-server-impl.dll", "llama.dll", "llama-common.dll", "mtmd.dll", "ggml.dll", "ggml-base.dll", "ggml-cpu-haswell.dll", "ggml-cpu-x64.dll", "ggml-vulkan.dll", "libomp.dll", "LICENSE-LLVM-OpenMP"},
			[]string{"llama-cli.exe", "llama-cli-impl.dll", "ggml-rpc.dll", "ggml-rpc-server.exe", "llama.exe"}},
		"windows/arm64": {"", []string{"llama-server.exe", "ggml-base.dll", "ggml-cpu.dll", "ggml-vulkan.dll"}, []string{"ggml-rpc.dll", "llama-cli.exe"}},
		"linux/amd64": {"2.34", []string{"llama-server", "libllama-server-impl.so", "libllama.so.1", "libllama-common.so.1.2.0", "libmtmd.so.1", "libggml.so.1", "libggml-base.so.1.3.0", "libggml-cpu-haswell.so", "libggml-vulkan.so", "LICENSE"},
			[]string{"llama-cli", "libllama-cli-impl.so", "libggml-rpc.so", "ggml-rpc-server", "llama"}},
		"linux/arm64": {"2.38", []string{"llama-server", "libggml-base.so.1", "libggml-cpu-armv8.2_1.so", "libggml-vulkan.so"}, []string{"libggml-rpc.so", "llama-cli"}},
	}
	if len(semanticImageDistributions) != len(platforms)+1 {
		t.Errorf("表にある環境 = %d, want %d（Termux を含む）", len(semanticImageDistributions), len(platforms)+1)
	}
	seen := map[string]bool{}
	for platform, want := range platforms {
		dist := semanticImageDistributions[platform]
		if len(dist.Archives) != 3 || dist.Archives[0].Folder == nil {
			t.Fatalf("%s の配布物がおかしい: %+v", platform, dist)
		}
		if dist.MinGlibc != want.glibc {
			t.Errorf("%s: MinGlibc = %q, want %q", platform, dist.MinGlibc, want.glibc)
		}
		engine := dist.Archives[0]
		if !strings.HasPrefix(engine.URL, "https://github.com/ggml-org/llama.cpp/releases/download/b13505/llama-b13505-bin-") || !strings.Contains(engine.URL, "vulkan") {
			t.Errorf("%s: バージョンを固定した URL でない: %s", platform, engine.URL)
		}
		if !sha256Form.MatchString(engine.SHA256) || engine.Size <= 0 || seen[engine.SHA256] {
			t.Errorf("%s: 比較する値がおかしい: %+v", platform, engine)
		}
		seen[engine.SHA256] = true
		for _, name := range want.files {
			if !engine.Folder.Wanted.MatchString(name) {
				t.Errorf("%s: 要る部品 %s を取り出さない", platform, name)
			}
		}
		for _, name := range want.unexpected {
			if engine.Folder.Wanted.MatchString(name) {
				t.Errorf("%s: 使わない %s を取り出す", platform, name)
			}
		}
	}
	if termux := semanticImageDistributions[termuxPlatform]; len(termux.Archives) != 2 {
		t.Errorf("Termux で取るのはモデルの2つだけのはず: %+v", termux)
	}
}

var sha256Form = regexp.MustCompile(`^[0-9a-f]{64}$`)

// 配布物の表の形。バージョンを上げるときの書き間違いを止める。
func TestVIPSDistributionsAreWellFormed(t *testing.T) {
	seen := map[string]bool{}
	for _, platform := range []string{"windows/amd64", "windows/arm64"} {
		dist, exists := vipsDistributions[platform]
		if !exists || len(dist.Archives) != 1 {
			t.Fatalf("%s の配布物がおかしい: %+v", platform, dist)
		}
		a := dist.Archives[0]
		arch := map[string]string{"windows/amd64": "-x64-", "windows/arm64": "-arm64-"}[platform]
		if !strings.HasPrefix(a.URL, "https://github.com/libvips/build-win64-mxe/releases/download/v"+dist.Version+"/") ||
			!strings.HasSuffix(a.URL, "-"+dist.Version+".zip") || !strings.Contains(a.URL, arch) {
			t.Errorf("%s: バージョンを固定した URL でない: %s", platform, a.URL)
		}
		if !sha256Form.MatchString(a.SHA256) || a.Size <= 0 || seen[a.SHA256] {
			t.Errorf("%s: 比較する値がおかしい: %+v", platform, a)
		}
		seen[a.SHA256] = true
		if a.Folder == nil || a.Folder.Tool != VIPS || !a.Folder.Wanted.MatchString(a.Folder.ToolFile) ||
			!strings.HasPrefix(a.Folder.Path, "vips-dev-"+dist.Version[:strings.LastIndex(dist.Version, ".")]) {
			t.Errorf("%s: 取り出すフォルダーがおかしい: %+v", platform, a.Folder)
		}
		for name, want := range map[string]bool{"libvips-42.dll": true, "libc++.dll": true, "libpng16-16.dll": true, "libpango-1.0-0.dll": true, "vipsthumbnail.exe": false, "a/b.dll": false} {
			if got := a.Folder.Wanted.MatchString(name); got != want {
				t.Errorf("%s を取り出すか = %v, want %v", name, got, want)
			}
		}
	}
	if len(vipsDistributions) != 2 {
		t.Errorf("表にある環境 = %d, want 2（Linux には公式の実行ファイルが無い）", len(vipsDistributions))
	}
}
