package external_tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
)

const (
	// defaultStallTimeout は、この間に1バイトも届かなければ打ち切る
	defaultStallTimeout = 60 * time.Second
	// defaultRetryWait は、通信の失敗の後にやり直すまでの待ち
	defaultRetryWait = 3 * time.Second
	// verifyTimeout は、動くかを確かめる1回の上限。初めて動かす実行ファイルは、ウイルス対策ソフトの検査で待たされる
	verifyTimeout = 2 * time.Minute
	// unusedDirMaxAge は、使われていないバージョンのフォルダーを消すまでの時間。
	// 同時に走っている別の install_tools が取っている途中のフォルダーを消さないために置く
	unusedDirMaxAge = 24 * time.Hour
	// termuxDefaultPrefix は Termux の $PREFIX のデフォルト値
	termuxDefaultPrefix = "/data/data/com.termux/files/usr"
)

// InstallOptions は Install の指定。
type InstallOptions struct {
	// IgnorePath は、PATH にあるものを「入っている」と数えない。
	// サーバをサービスなど別の利用者で動かしていると、install_tools からは見える PATH のものがサーバからは見えない
	IgnorePath bool
}

// Status は install_tools --list の1行。
type Status struct {
	Name      string
	Installed bool
	// Source は SourceGkill / SourceSystem / SourceNone
	Source string
	// Version は install_tools が入れたバージョン（PATH のものは調べないので空）
	Version string
	// Installable は、この環境で install_tools が入れられるか
	Installable bool
	// UpdateAvailable は、install_tools が入れたものが、この gkill が指定しているバージョンと違うか
	UpdateAvailable bool
	DownloadBytes   int64
	Path            string
}

// Line はインストーラーなどが読む1行。空白を含みうる path は必ず最後に置く。
func (s Status) Line() string {
	return fmt.Sprintf("tool=%s installed=%s source=%s version=%s installable=%s update=%s download_bytes=%d path=%s",
		s.Name, digit(s.Installed), s.Source, s.Version, digit(s.Installable), digit(s.UpdateAvailable), s.DownloadBytes, s.Path)
}

func digit(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

// installer は入れる・外す処理と、その環境（テストで差し替える）。
type installer struct {
	toolsDir string
	platform string // GOOS/GOARCH
	// termuxPkg は Termux の pkg の場所。Termux でなければ空
	termuxPkg string
	// glibcVersion は、この端末の glibc のバージョン（"2.31" など）。glibc でない・分からないときは空
	glibcVersion func() string
	// distributions は distributionsOfPackages と同じ形
	distributions map[string]map[string]distribution
	client        *http.Client
	stallTimeout  time.Duration
	retryWait     time.Duration
	verify        func(ctx context.Context, tool string, path string) error
	runCommand    func(ctx context.Context, out io.Writer, name string, args ...string) error
	out           io.Writer
}

func newInstaller(out io.Writer) *installer {
	return &installer{
		toolsDir:      ToolsDir(),
		platform:      runtime.GOOS + "/" + runtime.GOARCH,
		termuxPkg:     findTermuxPkg(),
		glibcVersion:  glibcVersion,
		distributions: distributionsOfPackages,
		client:        newDownloadClient(),
		stallTimeout:  defaultStallTimeout,
		retryWait:     defaultRetryWait,
		verify:        verifyTool,
		runCommand:    runCommand,
		out:           out,
	}
}

// findTermuxPkg は、Termux の中で動いていれば pkg コマンドの場所を返す。
// Termux:Boot や Tasker から起動すると環境変数が足りないことがあるので、デフォルトの場所も見る。
func findTermuxPkg() string {
	if runtime.GOOS != "android" && runtime.GOOS != "linux" {
		return ""
	}
	for _, prefix := range []string{os.Getenv("PREFIX"), termuxDefaultPrefix} {
		if !strings.Contains(prefix, "com.termux") {
			continue
		}
		pkg := filepath.Join(prefix, "bin", "pkg")
		if info, err := os.Stat(pkg); err == nil && isExecutableFile(info) {
			return pkg
		}
	}
	return ""
}

// glibcVersion は、この端末の glibc のバージョンを返す。glibc でない・分からないときは空（そのときは試してみる）。
func glibcVersion() string {
	if runtime.GOOS != "linux" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "getconf", "GNU_LIBC_VERSION").Output()
	if err != nil {
		return ""
	}
	version, found := strings.CutPrefix(strings.TrimSpace(string(output)), "glibc ")
	if !found {
		return ""
	}
	return version
}

// isOlderVersion は "2.31" の形のバージョンを比べる。読めない形なら false（古いとは言わない）。
func isOlderVersion(version string, required string) bool {
	var major, minor, requiredMajor, requiredMinor int
	if _, err := fmt.Sscanf(version, "%d.%d", &major, &minor); err != nil {
		return false
	}
	if _, err := fmt.Sscanf(required, "%d.%d", &requiredMajor, &requiredMinor); err != nil {
		return false
	}
	return major < requiredMajor || (major == requiredMajor && minor < requiredMinor)
}

// usesTermuxPkg は、Termux のパッケージとして入れるものかを返す（モデルは実行ファイルではないので、ほかの環境と同じに取る）。
func (i *installer) usesTermuxPkg(name string) bool {
	return i.termuxPkg != "" && name == PackageFFMPEG
}

// distribution は、この環境で使える配布物を返す。無ければ、その理由を返す。
func (i *installer) distribution(name string) (dist distribution, unsupported error) {
	dist, ok := i.distributions[name][anyPlatform]
	if !ok && i.termuxPkg != "" && !strings.HasSuffix(i.platform, "/arm") && !strings.HasSuffix(i.platform, "/386") {
		// 32ビットの Termux には、画像用のモデルを動かすプログラムのパッケージが無い
		dist, ok = i.distributions[name][termuxPlatform]
	}
	if !ok {
		dist, ok = i.distributions[name][i.platform]
	}
	if !ok {
		return distribution{}, fmt.Errorf(cli_lang.Text("この環境（%s）には、自動でインストールできる配布物がありません", "there is no build that can be installed automatically for this environment (%s)"), i.platform)
	}
	if glibc := i.glibcVersion(); isOlderVersion(glibc, dist.MinGlibc) {
		return distribution{}, fmt.Errorf(cli_lang.Text("この端末の glibc（%s）では、配布物が動きません（%s 以降が必要です）", "the build does not run with the glibc of this device (%s); %s or later is required"), glibc, dist.MinGlibc)
	}
	return dist, nil
}

func (i *installer) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(i.out, format, args...)
}

// ParsePackageNames はコマンドの引数（all か、ものの名前）を並びにする。空なら all と同じ。
func ParsePackageNames(args []string) ([]string, error) {
	names := []string{}
	add := func(packageNames ...string) {
		for _, name := range packageNames {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	if len(args) == 0 {
		add(defaultPackageNames...)
	}
	for _, arg := range args {
		switch {
		case arg == "all":
			add(defaultPackageNames...)
		case slices.Contains(PackageNames, arg):
			add(arg)
		default:
			return nil, fmt.Errorf(cli_lang.Text("インストールできるものの名前ではありません: %q（all・%s のどれか）", "not something that can be installed: %q (one of all, %s)"), arg, strings.Join(PackageNames, ", "))
		}
	}
	return names, nil
}

// Install は指定されたものを入れる。入っていれば何もしないで成功する。1つ失敗しても残りは続ける。
func Install(ctx context.Context, out io.Writer, names []string, options InstallOptions) error {
	i := newInstaller(out)
	return i.each(names, func(name string) error { return i.install(ctx, name, options) })
}

// Remove は install_tools が置いたものを消す。PATH にあるものには触らない。
func Remove(out io.Writer, names []string) error {
	i := newInstaller(out)
	return i.each(names, i.remove)
}

// Statuses は今の状態を返す。ホームには何も作らない。
func Statuses(names []string) []Status {
	i := newInstaller(io.Discard)
	statuses := []Status{}
	for _, name := range names {
		statuses = append(statuses, i.status(name))
	}
	return statuses
}

func (i *installer) each(names []string, do func(name string) error) error {
	errs := []error{}
	for _, name := range names {
		if err := do(name); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	return errors.Join(errs...)
}

// findAll は、ものに含まれるツールが全部揃っていれば、それらを返す。
// モデルは、入っているフォルダーを1つのツールとして返す。
func (i *installer) findAll(name string) ([]Tool, bool) {
	if name == PackageSemantic {
		model, ok := findSemanticModel(i.toolsDir)
		return []Tool{{Name: name, Path: model.Dir, Source: SourceGkill}}, ok
	}
	if name == PackageSemanticImage {
		model, ok := findSemanticImageModel(i.toolsDir)
		return []Tool{{Name: name, Path: model.Dir, Source: SourceGkill}}, ok
	}
	tools := []Tool{}
	for _, toolName := range toolsOfPackage[name] {
		tool, ok := find(i.toolsDir, toolName)
		if !ok {
			return nil, false
		}
		tools = append(tools, tool)
	}
	return tools, true
}

func allFromGkill(tools []Tool) bool {
	return !slices.ContainsFunc(tools, func(tool Tool) bool { return tool.Source != SourceGkill })
}

func (i *installer) status(name string) Status {
	status := Status{Name: name, Source: SourceNone}
	dist, unsupported := i.distribution(name)
	supported := unsupported == nil
	status.Installable = supported || i.usesTermuxPkg(name)
	if supported && !i.usesTermuxPkg(name) {
		status.DownloadBytes = dist.downloadBytes()
	}
	tools, ok := i.findAll(name)
	if !ok {
		return status
	}
	status.Installed = true
	status.Source = SourceSystem
	status.Path = tools[0].Path
	if allFromGkill(tools) {
		record, _ := readInstallRecord(i.packageDir(name))
		status.Source = SourceGkill
		status.Version = record.Version
		status.UpdateAvailable = supported && record.Version != dist.Version
	}
	return status
}

func (i *installer) packageDir(name string) string { return filepath.Join(i.toolsDir, name) }

func (i *installer) install(ctx context.Context, name string, options InstallOptions) error {
	defer forgetLookups()
	i.removeUnusedDirs(name)

	dist, unsupported := i.distribution(name)
	supported := unsupported == nil
	if tools, ok := i.findAll(name); ok {
		if allFromGkill(tools) {
			record, _ := readInstallRecord(i.packageDir(name))
			if !supported || record.Version == dist.Version {
				if err := i.verifyAll(ctx, tools); err == nil {
					i.printf(cli_lang.Text("%s: %s が入っています（%s）\n", "%s: %s is already installed (%s)\n"), name, record.Version, tools[0].Path)
					return nil
				} else if !supported {
					return err
				}
				// 入っているのに動かない（後から破損した・消された）ときは、入れ直す
			}
		} else if !options.IgnorePath || i.usesTermuxPkg(name) {
			i.printf(cli_lang.Text("%s: この端末に入っているものを使います（%s）\n", "%s: using the one already on this device (%s)\n"), name, tools[0].Path)
			if !i.usesTermuxPkg(name) {
				i.printf("%s", cli_lang.Text(
					"  gkill をサービスなど別の利用者で動かしていて見つけられないときは、--ignore_path を付けると gkill 専用にインストールします\n",
					"  If gkill runs as another user (for example as a service) and cannot find it, add --ignore_path to install a copy for gkill only\n"))
			}
			return nil
		}
	}

	if i.usesTermuxPkg(name) {
		return i.installByTermuxPkg(ctx, name)
	}
	if !supported {
		return fmt.Errorf(cli_lang.Text("%w。%s", "%w. %s"), unsupported, i.manualGuide(name))
	}
	if err := i.installDistribution(ctx, name, dist); err != nil {
		if ctx.Err() != nil {
			return errors.New(cli_lang.Text("中止しました。途中までダウンロードしたファイルは削除しました", "cancelled; the partly downloaded files were removed"))
		}
		return fmt.Errorf(cli_lang.Text("インストールできませんでした。何も変更していません: %w。%s", "could not be installed; nothing was changed: %w. %s"), err, i.manualGuide(name))
	}
	return nil
}

// installDistribution は、新しいフォルダーへ置き、動くことを確かめてから、インストール記録を書き換えて使うバージョンを切り替える。
// 途中で失敗したら新しいフォルダーを消すだけでよく、今まで使っていたバージョンはそのまま残る。
// 今までのバージョンのフォルダーは、動いている ffmpeg が使用中のことがあるので、ここでは消さない（次の実行で消える）。
func (i *installer) installDistribution(ctx context.Context, name string, dist distribution) (err error) {
	if name == PackageSemanticImage && i.termuxPkg != "" {
		if err := i.installLlamaServerByTermuxPkg(ctx); err != nil {
			return err
		}
	}
	i.printf(cli_lang.Text("%s: %s をインストールします（ダウンロード %s、配布元 %s）\n", "%s: installing %s (download %s, from %s)\n"), name, dist.Version, megabytes(dist.downloadBytes()), dist.Origin)

	packageDir := i.packageDir(name)
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		return err
	}
	versionDir, err := os.MkdirTemp(packageDir, dist.Version+"-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(versionDir)
			_ = os.Remove(packageDir) // 空なら消える
			_ = os.Remove(i.toolsDir)
		}
	}()
	// MkdirTemp は 0700 で作る。サーバを別の利用者で動かしていても読めるようにする
	if err := os.Chmod(versionDir, 0o755); err != nil {
		return err
	}

	record := installRecord{Version: dist.Version, Source: SourceGkill, Dir: filepath.Base(versionDir), Files: map[string]string{}}
	tools := []Tool{}
	for _, a := range dist.Archives {
		record.URLs = append(record.URLs, a.URL)
		if a.SaveAs != "" {
			if !isPlainFileName(a.SaveAs) {
				return fmt.Errorf("invalid file name in the catalog: %q", a.SaveAs)
			}
			path := filepath.Join(versionDir, a.SaveAs)
			if err := i.download(ctx, a, path); err != nil {
				return err
			}
			// download は 0600 で作る。サーバを別の利用者で動かしていても読めるようにする
			if err := os.Chmod(path, 0o644); err != nil {
				return err
			}
			continue
		}
		archivePath := filepath.Join(versionDir, "download.tmp")
		if err := i.download(ctx, a, archivePath); err != nil {
			return err
		}
		if a.Folder != nil {
			if err := extractFolder(archivePath, a.Folder, versionDir); err != nil {
				return err
			}
			record.Files[a.Folder.Tool] = a.Folder.ToolFile
		} else if err := extract(archivePath, a.Files, versionDir); err != nil {
			return err
		}
		if err := os.Remove(archivePath); err != nil {
			return err
		}
		for _, file := range a.Files {
			if file.Tool != "" {
				record.Files[file.Tool] = file.Name
				tools = append(tools, Tool{Name: file.Tool, Path: filepath.Join(versionDir, file.Name)})
			}
		}
	}
	if name == PackageSemantic || name == PackageSemanticImage {
		tools = []Tool{{Name: name, Path: versionDir}}
	}
	if err := i.verifyAll(ctx, tools); err != nil {
		return err
	}
	record.InstalledAt = time.Now()
	if err := writeInstallRecord(packageDir, record); err != nil {
		return err
	}
	i.printf(cli_lang.Text("%s: インストールしました（%s）。gkill の再起動は必要ありません\n", "%s: installed (%s). gkill does not need to be restarted\n"), name, versionDir)
	if name == PackageSemantic {
		i.printf("%s", cli_lang.Text(
			"  意味で探すには、記録から作る意味検索用のデータも必要です。gkill を動かしたまま gkill_server generate_semantic_cache all を実行してください（記録が多いと数時間かかります。途中で止めても続きから作れます）\n",
			"  Searching by meaning also needs data prepared from your records. While gkill is running, run: gkill_server generate_semantic_cache all (this can take hours if you have many records; you can stop it and continue later)\n"))
		return nil
	}
	if name == PackageSemanticImage {
		i.printf("%s", cli_lang.Text(
			"  画像を意味で探すには、画像を調べたデータも要ります。gkill を動かしたまま gkill_server generate_semantic_cache all を実行してください（1枚に数秒かかります。新しい画像から作り、途中で止めても続きから作れます）\n",
			"  Searching images by meaning also needs data prepared from your images. While gkill is running, run: gkill_server generate_semantic_cache all (this takes a few seconds per image, starting with the newest; you can stop it and continue later)\n"))
		return nil
	}
	i.printf("%s", cli_lang.Text(
		"  これからは動画のサムネイルと、ブラウザで再生できない動画を変換したものが作られます。動画が多いと、その分の保存容量を使います\n",
		"  From now on, video thumbnails and converted copies of videos that browsers cannot play are created. They take up space if you have many videos\n"))
	return nil
}

// installByTermuxPkg は、Termux のパッケージとして入れる（Termux 向けに作られたものでないと動かない）。
// 入れた日時だけをインストール記録に書く（それより前に付いた「サムネイルを作れない」の記録を無効にするため）。
func (i *installer) installByTermuxPkg(ctx context.Context, name string) error {
	i.printf(cli_lang.Text("%s: Termux のパッケージをインストールします（pkg install -y %s）\n", "%s: installing the Termux package (pkg install -y %s)\n"), name, name)
	if err := i.runCommand(ctx, i.out, i.termuxPkg, "install", "-y", name); err != nil {
		return fmt.Errorf(cli_lang.Text("pkg install -y %s に失敗しました: %w", "pkg install -y %s failed: %w"), name, err)
	}
	tools, ok := i.findAll(name)
	if !ok {
		return fmt.Errorf(cli_lang.Text("pkg install -y %s は終わりましたが、%s が見つかりません", "pkg install -y %s finished, but %s was not found"), name, strings.Join(toolsOfPackage[name], cli_lang.Text("・", " or ")))
	}
	if err := i.verifyAll(ctx, tools); err != nil {
		return err
	}
	packageDir := i.packageDir(name)
	if err := os.MkdirAll(packageDir, 0o755); err != nil {
		return err
	}
	if err := writeInstallRecord(packageDir, installRecord{Source: SourceSystem, InstalledAt: time.Now()}); err != nil {
		return err
	}
	i.printf(cli_lang.Text("%s: インストールしました（%s）。gkill の再起動は必要ありません\n", "%s: installed (%s). gkill does not need to be restarted\n"), name, tools[0].Path)
	return nil
}

// installLlamaServerByTermuxPkg は、画像用のモデルを動かすプログラムを Termux のパッケージで入れる。
func (i *installer) installLlamaServerByTermuxPkg(ctx context.Context) error {
	if _, ok := findInPath(LlamaServer); ok {
		return nil
	}
	const packageName = "llama-cpp"
	i.printf(cli_lang.Text("%s: Termux のパッケージを入れます（pkg install -y %s）\n", "%s: installing the Termux package (pkg install -y %s)\n"), PackageSemanticImage, packageName)
	if err := i.runCommand(ctx, i.out, i.termuxPkg, "install", "-y", packageName); err != nil {
		return fmt.Errorf(cli_lang.Text("pkg install -y %s に失敗しました: %w", "pkg install -y %s failed: %w"), packageName, err)
	}
	if _, ok := findInPath(LlamaServer); !ok {
		return fmt.Errorf(cli_lang.Text("pkg install -y %s は終わりましたが、%s が見つかりません", "pkg install -y %s finished, but %s was not found"), packageName, LlamaServer)
	}
	return nil
}

func (i *installer) remove(name string) error {
	defer forgetLookups()
	packageDir := i.packageDir(name)
	record, err := readInstallRecord(packageDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		i.printf(cli_lang.Text("%s: インストール記録を読めないので、フォルダーごと削除します: %v\n", "%s: cannot read the install record, so its folder is removed: %v\n"), name, err)
	}
	if _, statErr := os.Stat(packageDir); errors.Is(statErr, fs.ErrNotExist) {
		i.printf(cli_lang.Text("%s: install_tools でインストールしたものはありません\n", "%s: nothing installed by install_tools\n"), name)
		return nil
	}

	// インストール記録を先に消す。残りを消せなくても、以後は使われない
	if err := os.Remove(filepath.Join(packageDir, installRecordFileName)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := retryForWindows(func() error { return os.RemoveAll(packageDir) }); err != nil {
		if name == PackageSemantic || name == PackageSemanticImage {
			return fmt.Errorf(cli_lang.Text("使わないようにしましたが、ファイルを削除できません（動いている gkill が使用中です。10 分ほど後にもう一度実行してください）: %w", "it is no longer used, but its files cannot be removed (the running gkill still has them open; try again in about 10 minutes): %w"), err)
		}
		return fmt.Errorf(cli_lang.Text("使わないようにしましたが、ファイルを削除できません（変換の途中なら、終わってからもう一度実行してください）: %w", "it is no longer used, but its files cannot be removed (if a conversion is running, try again after it finishes): %w"), err)
	}
	_ = os.Remove(i.toolsDir) // 空なら消える
	if record.Source == SourceSystem {
		i.printf(cli_lang.Text("%s: OS のパッケージとしてインストールしたものなので、そのまま残しました（削除する場合は pkg uninstall %s）\n", "%s: it was installed as an OS package, so it was left in place (to remove it: pkg uninstall %s)\n"), name, name)
		return nil
	}
	i.printf(cli_lang.Text("%s: 削除しました\n", "%s: removed\n"), name)
	return nil
}

// removeUnusedDirs は、インストール記録が示していないバージョンのフォルダー（前のバージョン・途中で止まったもの）を消す。
// 消せなくても止めない（使われないだけで害は無く、次の実行でまた試す）。
func (i *installer) removeUnusedDirs(name string) {
	packageDir := i.packageDir(name)
	entries, err := os.ReadDir(packageDir)
	if err != nil {
		return
	}
	record, err := readInstallRecord(packageDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return
	}
	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || entry.Name() == record.Dir || entry.Name() == installRecordFileName || time.Since(info.ModTime()) < unusedDirMaxAge {
			continue
		}
		_ = os.RemoveAll(filepath.Join(packageDir, entry.Name()))
	}
}

func (i *installer) verifyAll(ctx context.Context, tools []Tool) error {
	for _, tool := range tools {
		if err := i.verify(ctx, tool.Name, tool.Path); err != nil {
			return fmt.Errorf(cli_lang.Text("%s がこの端末で動きません: %w", "%s does not run on this device: %w"), tool.Name, err)
		}
	}
	return nil
}

// manualGuide は、手動でインストールするときの案内。
func (i *installer) manualGuide(name string) string {
	if name == PackageSemanticImage && i.platform == "linux/amd64" || name == PackageSemanticImage && i.platform == "linux/arm64" {
		return cli_lang.Text("libgomp1 が無いと動きません（sudo apt install libgomp1）。通信できる状態で、もう一度実行してください", "It needs libgomp1 (sudo apt install libgomp1). Try again when the network is available")
	}
	if name == PackageSemantic || name == PackageSemanticImage {
		return cli_lang.Text("ネットワークにつながる状態で、もう一度実行してください", "Try again when the network is available")
	}
	goos, _, _ := strings.Cut(i.platform, "/")
	command := ""
	switch goos {
	case "windows":
		command = "winget install Gyan.FFmpeg"
	case "darwin":
		command = "brew install ffmpeg"
	case "linux":
		command = "sudo apt install ffmpeg"
	default:
		return cli_lang.Text("この環境では ffmpeg を使えません", "ffmpeg cannot be used in this environment")
	}
	return fmt.Sprintf(cli_lang.Text("手動でインストールする場合: %s", "To install it yourself: %s"), command)
}

// verifyTool は、置いたものがこの端末で動くかを確かめる。path は実行ファイル（モデルはフォルダー）。
func verifyTool(ctx context.Context, tool string, path string) error {
	if tool == PackageSemantic {
		return verifySemanticModel(ctx, path)
	}
	if tool == PackageSemanticImage {
		return verifySemanticImageModel(ctx, path)
	}
	verifyCtx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	output, err := exec.CommandContext(verifyCtx, path, "-version").CombinedOutput()
	firstLine, _, _ := strings.Cut(strings.TrimSpace(string(output)), "\n")
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(firstLine))
	}
	if !strings.HasPrefix(firstLine, tool+" version ") {
		return fmt.Errorf("unexpected output of -version: %q", firstLine)
	}
	return nil
}

func runCommand(ctx context.Context, out io.Writer, name string, args ...string) error {
	// 標準入力はつながない（/dev/null）。pkg が質問したときに、答えを待って止まらないようにする
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdout = out
	cmd.Stderr = out
	return cmd.Run()
}

// writeInstallRecord はインストール記録を差し替える。書いている途中の内容を読まれないように、別の名前で書いてから置き換える。
func writeInstallRecord(packageDir string, record installRecord) error {
	content, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(packageDir, installRecordFileName+".*.tmp")
	if err != nil {
		return err
	}
	_, writeErr := temp.Write(append(content, '\n'))
	if err := errors.Join(writeErr, temp.Close(), os.Chmod(temp.Name(), 0o644)); err != nil {
		_ = os.Remove(temp.Name())
		return err
	}
	if err := retryForWindows(func() error { return os.Rename(temp.Name(), filepath.Join(packageDir, installRecordFileName)) }); err != nil {
		_ = os.Remove(temp.Name())
		return err
	}
	return nil
}

// retryForWindows は、少しの間だけやり直す。Windows では、読んでいる最中のファイルの差し替えや、
// 実行が終わった直後の実行ファイルの削除（ウイルス対策ソフトが開いている）が一瞬だけ失敗する。
func retryForWindows(do func() error) error {
	err := do()
	for attempt := 0; err != nil && runtime.GOOS == "windows" && attempt < 20; attempt++ {
		time.Sleep(100 * time.Millisecond)
		err = do()
	}
	return err
}
