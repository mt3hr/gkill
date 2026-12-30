package external_tools

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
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
	// listGPUs は SemanticImageModel.ListGPUs
	listGPUs func(ctx context.Context, model SemanticImageModel) ([]semantic_engine.Device, error)
	// hasGPUDevice は、OS に GPU の装置があるか（使えるとは限らない）。分からなければ false
	hasGPUDevice func() bool
	out          io.Writer
}

func newInstaller(out io.Writer) *installer {
	return &installer{
		toolsDir:      ToolsDir(),
		platform:      runtime.GOOS + "/" + runtime.GOARCH,
		termuxPkg:     findTermuxPkg(),
		glibcVersion:  glibcVersion,
		distributions: withLlamaServer(distributionsOfPackages),
		client:        newDownloadClient(),
		stallTimeout:  defaultStallTimeout,
		retryWait:     defaultRetryWait,
		verify:        verifyTool,
		runCommand:    runCommand,
		listGPUs: func(ctx context.Context, model SemanticImageModel) ([]semantic_engine.Device, error) {
			return model.ListGPUs(ctx)
		},
		hasGPUDevice: hasGPUDevice,
		out:          out,
	}
}

// withLlamaServer は、利用者が選ぶものの表に、文の意味検索と一緒に入れるものを足す。
func withLlamaServer(distributions map[string]map[string]distribution) map[string]map[string]distribution {
	distributions = maps.Clone(distributions)
	distributions[packageLlamaServer] = llamaServerDistributions
	return distributions
}

// hasGPUDevice は、Linux の GPU の装置のファイルを探す。GPU があるのに、使うための部品が足りないことを見分けるため。
func hasGPUDevice() bool {
	for _, pattern := range []string{"/dev/dri/renderD*", "/dev/nvidia0"} {
		if found, err := filepath.Glob(pattern); err == nil && len(found) != 0 {
			return true
		}
	}
	return false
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

// termuxPrefix は、pkg コマンドの場所（$PREFIX/bin/pkg）から $PREFIX を返す。
func termuxPrefix(pkg string) string { return filepath.Dir(filepath.Dir(pkg)) }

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
	return i.termuxPkg != "" && termuxPackages[name] != ""
}

// hasTermuxLlamaServer は、画像用のモデルを動かすプログラムを Termux のパッケージで入れられるか。32ビットの Termux には無い。
func (i *installer) hasTermuxLlamaServer() bool {
	return i.termuxPkg != "" && !strings.HasSuffix(i.platform, "/arm") && !strings.HasSuffix(i.platform, "/386")
}

// unsupportedError は、この環境では自動で入れられない理由（配布物が無い・glibc が古い）。
// ダウンロードの失敗などと違い、何度やり直しても変わらないので、all のときは飛ばす。
type unsupportedError struct{ error }

// distribution は、この環境で使える配布物を返す。無ければ、その理由（unsupportedError）を返す。
//
// 画像用のモデルを動かすプログラムの配布物が無くても（32ビットの ARM や、glibc の古い Linux）、利用者が用意した llama-server が
// PATH にあれば、モデルだけの配布物を返す。配布物が動く環境では、PATH にあっても配布物のほうを使う（バージョンが合うと分かっているため）。
func (i *installer) distribution(name string) (distribution, error) {
	dist, unsupported := i.officialDistribution(name)
	if unsupported == nil || name != PackageSemanticImage {
		return dist, unsupported
	}
	modelOnly, ok := i.distributions[name][termuxPlatform]
	if _, found := findInPath(LlamaServer); !ok || !found {
		return dist, unsupported
	}
	modelOnly.UsesProgramInPath = true
	return modelOnly, nil
}

func (i *installer) officialDistribution(name string) (dist distribution, unsupported error) {
	dist, ok := i.distributions[name][anyPlatform]
	if !ok && i.hasTermuxLlamaServer() {
		dist, ok = i.distributions[name][termuxPlatform]
	}
	if !ok {
		dist, ok = i.distributions[name][i.platform]
	}
	if !ok {
		return distribution{}, unsupportedError{fmt.Errorf(cli_lang.Text("この環境（%s）には、自動でインストールできる配布物がありません", "there is no build that can be installed automatically for this environment (%s)"), i.platform)}
	}
	if glibc := i.glibcVersion(); isOlderVersion(glibc, dist.MinGlibc) {
		return distribution{}, unsupportedError{fmt.Errorf(cli_lang.Text("この端末の glibc（%s）では、配布物が動きません（%s 以降が必要です）", "the build does not run with the glibc of this device (%s); %s or later is required"), glibc, dist.MinGlibc)}
	}
	return dist, nil
}

func (i *installer) printf(format string, args ...any) {
	_, _ = fmt.Fprintf(i.out, format, args...)
}

// Selection はコマンドの引数で選ばれたもの。
type Selection struct {
	Names []string
	// Named は、そのうち名前で指定されたもの。all で選ばれただけのものは、この環境に配布物が無ければ飛ばし、
	// 名前で指定されたものは失敗にする
	Named []string
}

// ParsePackageNames はコマンドの引数（all か、ものの名前）を読む。空なら all と同じ。
func ParsePackageNames(args []string) (Selection, error) {
	selection := Selection{}
	add := func(packageNames ...string) {
		for _, name := range packageNames {
			if !slices.Contains(selection.Names, name) {
				selection.Names = append(selection.Names, name)
			}
		}
	}
	if len(args) == 0 {
		add(PackageNames...)
	}
	for _, arg := range args {
		switch {
		case arg == "all":
			add(PackageNames...)
		case slices.Contains(PackageNames, arg):
			add(arg)
			selection.Named = append(selection.Named, arg)
		default:
			return Selection{}, fmt.Errorf(cli_lang.Text("インストールできるものの名前ではありません: %q（all・%s のどれか）", "not something that can be installed: %q (one of all, %s)"), arg, strings.Join(PackageNames, ", "))
		}
	}
	return selection, nil
}

// Install は選ばれたものを入れる。入っていれば何もしないで成功する。1つ失敗しても残りは続ける。
func Install(ctx context.Context, out io.Writer, selection Selection, options InstallOptions) error {
	return newInstaller(out).installSelected(ctx, selection, options)
}

// installSelected は選ばれたものを順に入れる。all で選ばれただけのものは、この環境で入れられなければ、
// 理由と手動で入れる方法を出して飛ばす（配布スクリプトが毎回 all を呼ぶので、失敗にすると、直しようのない失敗が毎回出る）。
func (i *installer) installSelected(ctx context.Context, selection Selection, options InstallOptions) error {
	err := i.each(selection.Names, func(name string) error {
		err := i.install(ctx, name, options)
		if errors.As(err, &unsupportedError{}) && !slices.Contains(selection.Named, name) {
			i.printf(cli_lang.Text("%s: 飛ばしました。%v\n", "%s: skipped: %v\n"), name, err)
			return nil
		}
		return err
	})
	if slices.Contains(selection.Names, PackageSemantic) && ctx.Err() == nil {
		i.installLlamaServer(ctx) // 画像用のモデルが入るかどうかが決まってから
	}
	return err
}

// installLlamaServer は、文を GPU で計算するためのプログラムを入れる。画像用のモデルと一緒に入っていれば、そちらを使う。
// 無くても CPU で計算できるので、入れられなくても失敗にしない。
func (i *installer) installLlamaServer(ctx context.Context) {
	defer forgetLookups()
	if _, ok := findSemanticModel(i.toolsDir); !ok {
		return
	}
	if _, ok := findSemanticImageModel(i.toolsDir); ok {
		// 前に文だけを入れたときのものは、もう使わない。使用中で消せなければ、次の実行でまた試す
		if err := os.Remove(filepath.Join(i.packageDir(packageLlamaServer), installRecordFileName)); err == nil || errors.Is(err, fs.ErrNotExist) {
			_ = os.RemoveAll(i.packageDir(packageLlamaServer))
		}
		return
	}
	giveUp := func(err error) {
		if ctx.Err() == nil {
			i.printf(cli_lang.Text("%s: 文を GPU で計算するためのプログラムを入れられなかったので、CPU で計算します: %v\n", "%s: the program for computing texts on the GPU could not be installed, so the CPU is used: %v\n"), PackageSemantic, err)
		}
	}
	if i.hasTermuxLlamaServer() {
		if err := i.installLlamaServerByTermuxPkg(ctx, PackageSemantic); err != nil {
			giveUp(err)
			return
		}
		i.installGPUPartByTermuxPkg(ctx, PackageSemantic)
		if program, ok := findInPath(LlamaServer); ok {
			i.printGPUs(ctx, SemanticImageModel{Program: program}, cli_lang.Text("文", "texts"))
		}
		return
	}
	i.removeUnusedDirs(packageLlamaServer)
	dist, unsupported := i.officialDistribution(packageLlamaServer)
	if unsupported != nil {
		return // CPU で計算するのに、要るものは無い
	}
	if dir, ok := i.installedDir(packageLlamaServer); ok {
		record, _ := readInstallRecord(i.packageDir(packageLlamaServer))
		if program, found := findLlamaServer(dir); found && filepath.Dir(program) == dir && record.Version == dist.Version {
			return
		}
	}
	if err := i.installDistribution(ctx, packageLlamaServer, dist); err != nil {
		giveUp(err)
	}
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
		status.DownloadBytes = i.bytesToDownload(name, dist)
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
				if supported && name == PackageSemanticImage && i.hasTermuxLlamaServer() {
					i.installGPUPartByTermuxPkg(ctx, name) // GPU を使わなかったころに入れた端末のため
				}
				if err := i.verifyAll(ctx, tools); err == nil {
					i.printf(cli_lang.Text("%s: %s が入っています（%s）\n", "%s: %s is already installed (%s)\n"), name, record.Version, tools[0].Path)
					if name == PackageSemanticImage {
						i.printGPUsForImages(ctx)
					}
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
		if err := i.installByTermuxPkg(ctx, name); err != nil {
			return fmt.Errorf(cli_lang.Text("%w。%s", "%w. %s"), err, i.manualGuide(name))
		}
		return nil
	}
	if !supported {
		return fmt.Errorf(cli_lang.Text("%w。%s", "%w. %s"), unsupported, i.manualGuideForUnsupported(name))
	}
	if err := i.installDistribution(ctx, name, dist); err != nil {
		if ctx.Err() != nil {
			return errors.New(cli_lang.Text("中止しました。途中までダウンロードしたファイルは削除しました", "cancelled; the partly downloaded files were removed"))
		}
		guide := i.manualGuide(name)
		if dist.UsesProgramInPath {
			guide = programInPathGuide()
		}
		return fmt.Errorf(cli_lang.Text("インストールできませんでした。何も変更していません: %w。%s", "could not be installed; nothing was changed: %w. %s"), err, guide)
	}
	return nil
}

// installDistribution は、新しいフォルダーへ置き、動くことを確かめてから、インストール記録を書き換えて使うバージョンを切り替える。
// 途中で失敗したら新しいフォルダーを消すだけでよく、今まで使っていたバージョンはそのまま残る。
// 今までのバージョンのフォルダーは、動いている ffmpeg が使用中のことがあるので、ここでは消さない（次の実行で消える）。
func (i *installer) installDistribution(ctx context.Context, name string, dist distribution) (err error) {
	if name == PackageSemanticImage && i.hasTermuxLlamaServer() {
		if err := i.installLlamaServerByTermuxPkg(ctx, name); err != nil {
			return err
		}
		i.installGPUPartByTermuxPkg(ctx, name)
	}
	if dist.UsesProgramInPath {
		// 大きいモデルを取ってから動かないと分かることがないように、先に確かめる
		program, _ := findInPath(LlamaServer)
		if err := i.verifyAll(ctx, []Tool{{Name: LlamaServer, Path: program}}); err != nil {
			return err
		}
		i.printf(cli_lang.Text("%s: この環境向けの配布物が無いので、この端末にある %s を使います（%s）\n", "%s: there is no build for this environment, so %s on this device is used (%s)\n"), name, LlamaServer, program)
	}
	i.printf(cli_lang.Text("%s: %s をインストールします（ダウンロード %s、配布元 %s）\n", "%s: installing %s (download %s, from %s)\n"), name, dist.Version, megabytes(i.bytesToDownload(name, dist)), dist.Origin)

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
			if i.reuseInstalledFile(name, a, path) {
				i.printf(cli_lang.Text("%s は、入っているものをそのまま使います\n", "%s is already on this device, so it is not downloaded again\n"), a.SaveAs)
			} else if err := i.download(ctx, a, path); err != nil {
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
			tools = append(tools, Tool{Name: a.Folder.Tool, Path: filepath.Join(versionDir, a.Folder.ToolFile)})
		}
		if len(a.Files) != 0 {
			if err := extract(archivePath, a.Files, versionDir); err != nil {
				return err
			}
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
	if name == PackageVIPS {
		i.printf("%s", cli_lang.Text(
			"  これからは、大きい写真などのサムネイルを速く作れます\n",
			"  From now on, thumbnails of large photos are created faster\n"))
		return nil
	}
	if name == PackageSemantic {
		i.printf("%s", cli_lang.Text(
			"  意味で探すには、記録から作る意味検索用のデータも必要です。gkill を動かしたまま gkill_server generate_semantic_cache all を実行してください（記録が多いと数時間かかります。途中で止めても続きから作れます）\n",
			"  Searching by meaning also needs data prepared from your records. While gkill is running, run: gkill_server generate_semantic_cache all (this can take hours if you have many records; you can stop it and continue later)\n"))
		return nil
	}
	if name == packageLlamaServer {
		i.printGPUs(ctx, SemanticImageModel{Program: tools[0].Path}, cli_lang.Text("文", "texts"))
		return nil
	}
	if name == PackageSemanticImage {
		i.printGPUsForImages(ctx)
		i.printf("%s", cli_lang.Text(
			"  画像を意味で探すには、画像を調べたデータも要ります。gkill を動かしたまま gkill_server generate_semantic_cache all を実行してください（GPU が使えなければ1枚に数秒かかります。新しい画像から作り、途中で止めても続きから作れます）\n",
			"  Searching images by meaning also needs data prepared from your images. While gkill is running, run: gkill_server generate_semantic_cache all (without a usable GPU this takes a few seconds per image, starting with the newest; you can stop it and continue later)\n"))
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
	packageName := termuxPackages[name]
	i.printf(cli_lang.Text("%s: Termux のパッケージをインストールします（pkg install -y %s）\n", "%s: installing the Termux package (pkg install -y %s)\n"), name, packageName)
	if err := i.runCommand(ctx, i.out, i.termuxPkg, "install", "-y", packageName); err != nil {
		return fmt.Errorf(cli_lang.Text("pkg install -y %s に失敗しました: %w", "pkg install -y %s failed: %w"), packageName, err)
	}
	tools, ok := i.findAll(name)
	if !ok {
		return fmt.Errorf(cli_lang.Text("pkg install -y %s は終わりましたが、%s が見つかりません", "pkg install -y %s finished, but %s was not found"), packageName, strings.Join(toolsOfPackage[name], cli_lang.Text("・", " or ")))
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

// installLlamaServerByTermuxPkg は、モデル（name）を動かすプログラムを Termux のパッケージで入れる。
func (i *installer) installLlamaServerByTermuxPkg(ctx context.Context, name string) error {
	if _, ok := findInPath(LlamaServer); ok {
		return nil
	}
	const packageName = "llama-cpp"
	i.printf(cli_lang.Text("%s: Termux のパッケージを入れます（pkg install -y %s）\n", "%s: installing the Termux package (pkg install -y %s)\n"), name, packageName)
	if err := i.runCommand(ctx, i.out, i.termuxPkg, "install", "-y", packageName); err != nil {
		return fmt.Errorf(cli_lang.Text("pkg install -y %s に失敗しました: %w", "pkg install -y %s failed: %w"), packageName, err)
	}
	if _, ok := findInPath(LlamaServer); !ok {
		return fmt.Errorf(cli_lang.Text("pkg install -y %s は終わりましたが、%s が見つかりません", "pkg install -y %s finished, but %s was not found"), packageName, LlamaServer)
	}
	return nil
}

// installGPUPartByTermuxPkg は、スマホの GPU で計算するための部品を Termux のパッケージで入れる。
// 無くても CPU で計算できるので、入れられなくても失敗にしない。
//
// 端末のドライバーにつなぐパッケージ（vulkan-loader-android）は入れない。ffmpeg と一緒に入る vulkan-loader-generic が消えるため
// （代わりのしくみは gpuLibraryDir）。
func (i *installer) installGPUPartByTermuxPkg(ctx context.Context, name string) {
	const packageName = "llama-cpp-backend-vulkan"
	if _, err := os.Stat(filepath.Join(termuxPrefix(i.termuxPkg), "lib", "libggml-vulkan.so")); !errors.Is(err, fs.ErrNotExist) {
		return
	}
	i.printf(cli_lang.Text("%s: GPU で計算するための Termux のパッケージを入れます（pkg install -y %s）\n", "%s: installing the Termux package for computing on the GPU (pkg install -y %s)\n"), name, packageName)
	if err := i.runCommand(ctx, i.out, i.termuxPkg, "install", "-y", packageName); err != nil {
		i.printf(cli_lang.Text("  入れられなかったので、CPU で計算します: %v\n", "  it could not be installed, so the CPU is used: %v\n"), err)
	}
}

// printGPUsForImages は、画像の計算に使える GPU を知らせる。
func (i *installer) printGPUsForImages(ctx context.Context) {
	if model, ok := findSemanticImageModel(i.toolsDir); ok {
		i.printGPUs(ctx, model, cli_lang.Text("画像", "images"))
	}
}

// printGPUs は、target（画像か文）の計算に使える GPU を知らせる。
func (i *installer) printGPUs(ctx context.Context, model SemanticImageModel, target string) {
	devices, err := i.listGPUs(ctx, model)
	if err != nil {
		i.printf(cli_lang.Text("  GPU を調べられなかったので、CPU で計算します: %s\n", "  the GPU could not be checked, so the CPU is used: %s\n"), semantic_engine.ErrorSummary(err))
		return
	}
	if len(devices) == 0 {
		i.printf("%s", cli_lang.Text("  使える GPU が見つからないので、CPU で計算します\n", "  no usable GPU was found, so the CPU is used\n"))
		if guide := i.gpuGuide(model); guide != "" {
			i.printf("  %s\n", guide)
		}
		return
	}
	names := []string{}
	for _, device := range devices {
		names = append(names, device.Name)
	}
	i.printf(cli_lang.Text("  GPU が見つかりました（%s）。初めて%sを計算するときに、CPU と GPU の速さを測り、一番速い方法を使います\n", "  found a GPU (%s). The CPU and the GPU are measured the first time %s are computed, and the fastest way is used\n"), strings.Join(names, ", "), target)
}

// gpuGuide は、GPU があるはずなのに見つからないときに、次にすることの案内。無ければ空。
// GPU は画像を計算するたびに探し直すので、後から使えるようになれば、入れ直さなくても使われる。
func (i *installer) gpuGuide(model SemanticImageModel) string {
	goos, _, _ := strings.Cut(i.platform, "/")
	switch {
	case i.termuxPkg != "":
		return ""
	case goos == "windows":
		return cli_lang.Text(
			"GPU があるのに見つからないときは、GPU のドライバーを新しくしてください。使えるようになれば、入れ直さなくても自動で使います",
			"If this PC has a GPU, update its driver. Once it works, it is used automatically without reinstalling")
	case goos != "linux" || !i.hasGPUDevice():
		return ""
	case !strings.HasPrefix(model.Program, i.toolsDir):
		return fmt.Sprintf(cli_lang.Text(
			"GPU はありますが、使えません。GPU で計算するには、GPU に対応した %s と、GPU のドライバーが要ります",
			"There is a GPU, but it cannot be used. It needs a %s built with GPU support and the GPU driver"), LlamaServer)
	}
	return cli_lang.Text(
		"GPU はありますが、使えません。Ubuntu や Debian では sudo apt install libvulkan1 mesa-vulkan-drivers を実行してください（NVIDIA の GPU では、NVIDIA のドライバーも要ります）。使えるようになれば、入れ直さなくても自動で使います",
		"There is a GPU, but it cannot be used. On Ubuntu or Debian, run: sudo apt install libvulkan1 mesa-vulkan-drivers (NVIDIA GPUs also need the NVIDIA driver). Once it works, it is used automatically without reinstalling")
}

// remove は name を消す。文の意味検索なら、一緒に入れたプログラムも消す。
func (i *installer) remove(name string) error {
	err := i.removePackage(name)
	if name == PackageSemantic {
		if _, statErr := os.Stat(i.packageDir(packageLlamaServer)); statErr == nil {
			err = errors.Join(err, i.removePackage(packageLlamaServer))
		}
	}
	return err
}

func (i *installer) removePackage(name string) error {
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
		if name == PackageSemantic || name == PackageSemanticImage || name == packageLlamaServer {
			return fmt.Errorf(cli_lang.Text("使わないようにしましたが、ファイルを削除できません（動いている gkill が使用中です。10 分ほど後にもう一度実行してください）: %w", "it is no longer used, but its files cannot be removed (the running gkill still has them open; try again in about 10 minutes): %w"), err)
		}
		return fmt.Errorf(cli_lang.Text("使わないようにしましたが、ファイルを削除できません（変換の途中なら、終わってからもう一度実行してください）: %w", "it is no longer used, but its files cannot be removed (if a conversion is running, try again after it finishes): %w"), err)
	}
	_ = os.Remove(i.toolsDir) // 空なら消える
	if record.Source == SourceSystem {
		i.printf(cli_lang.Text("%s: OS のパッケージとしてインストールしたものなので、そのまま残しました（削除する場合は pkg uninstall %s）\n", "%s: it was installed as an OS package, so it was left in place (to remove it: pkg uninstall %s)\n"), name, termuxPackages[name])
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

// manualGuide は、入れるのに失敗したときに、手動で入れる（やり直す）方法の案内。
func (i *installer) manualGuide(name string) string {
	if i.termuxPkg != "" && name != PackageSemantic {
		// Termux のパッケージは、ほかのパッケージが古いままだと、入っても動かないことがある（部品の組み合わせが合わない）
		return cli_lang.Text("ネットワークにつながる状態で pkg upgrade を実行してから、もう一度実行してください", "While the network is available, run pkg upgrade, then try again")
	}
	if name == PackageSemanticImage && (i.platform == "linux/amd64" || i.platform == "linux/arm64") {
		return cli_lang.Text("libgomp1 が無いと動きません（sudo apt install libgomp1）。通信できる状態で、もう一度実行してください", "It needs libgomp1 (sudo apt install libgomp1). Try again when the network is available")
	}
	if name == PackageSemantic || name == PackageSemanticImage {
		return cli_lang.Text("ネットワークにつながる状態で、もう一度実行してください", "Try again when the network is available")
	}
	goos, _, _ := strings.Cut(i.platform, "/")
	if name == PackageVIPS && goos == "windows" {
		return cli_lang.Text(
			"手動でインストールする場合: https://github.com/libvips/build-win64-mxe/releases の zip を展開し、中の bin フォルダーを PATH に追加します",
			"To install it yourself: extract a zip from https://github.com/libvips/build-win64-mxe/releases and add its bin folder to PATH")
	}
	command := map[string]map[string]string{
		PackageFFMPEG: {"windows": "winget install Gyan.FFmpeg --source winget", "darwin": "brew install ffmpeg", "linux": "sudo apt install ffmpeg"},
		PackageVIPS:   {"darwin": "brew install vips", "linux": "sudo apt install libvips-tools"},
	}[name][goos]
	if command == "" {
		return fmt.Sprintf(cli_lang.Text("この環境では %s を使えません", "%s cannot be used in this environment"), name)
	}
	return fmt.Sprintf(cli_lang.Text("手動でインストールする場合: %s", "To install it yourself: %s"), command)
}

// programInPathGuide は、利用者が用意した llama-server で動かなかったときの案内。
func programInPathGuide() string {
	return fmt.Sprintf(cli_lang.Text(
		"PATH にある %s が古いか、この端末のメモリーが足りない可能性があります。新しい %s に替えてから、もう一度実行してください",
		"The %s in PATH may be too old, or this device may not have enough memory. Replace %s with a newer one, then try again"), LlamaServer, LlamaServer)
}

// manualGuideForUnsupported は、この環境に配布物が無いときの案内。
func (i *installer) manualGuideForUnsupported(name string) string {
	if name == PackageSemanticImage {
		return fmt.Sprintf(cli_lang.Text(
			"llama.cpp（https://github.com/ggml-org/llama.cpp）の %s を自分で用意して PATH に置くと、使えることがあります。無くても、gkill のほかの機能はそのまま使えます",
			"It may work if you build %s from llama.cpp (https://github.com/ggml-org/llama.cpp) yourself and put it in PATH. The rest of gkill works as usual without it"), LlamaServer)
	}
	if name == PackageSemantic {
		return cli_lang.Text("手動でインストールする方法もありません。gkill のほかの機能は、そのまま使えます", "There is no way to install it yourself either; the rest of gkill works as usual")
	}
	return i.manualGuide(name)
}

// toolVersionChecks は、ツールが動くかを確かめるときの引数と、出力に必ずある行の先頭。
var toolVersionChecks = map[string]struct{ argument, linePrefix string }{
	FFMPEG:  {"-version", "ffmpeg version "},
	FFPROBE: {"-version", "ffprobe version "},
	VIPS:    {"--version", "vips-"},
	// 利用者が用意したもの（distribution.UsesProgramInPath）
	LlamaServer: {"--version", "version: "},
}

// verifyTool は、置いたものがこの端末で動くかを確かめる。path は実行ファイル（モデルはフォルダー）。
func verifyTool(ctx context.Context, tool string, path string) error {
	if tool == PackageSemantic {
		return verifySemanticModel(ctx, path)
	}
	if tool == PackageSemanticImage {
		return verifySemanticImageModel(ctx, path)
	}
	check, ok := toolVersionChecks[tool]
	if !ok {
		return fmt.Errorf("no way to check %q", tool)
	}
	verifyCtx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	output, err := exec.CommandContext(verifyCtx, path, check.argument).CombinedOutput()
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	if err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(lines[0]))
	}
	// 警告が先に出ることがあるので、1行目に限らない
	if !slices.ContainsFunc(lines, func(line string) bool { return strings.HasPrefix(line, check.linePrefix) }) {
		return fmt.Errorf("unexpected output of %s: %q", check.argument, strings.TrimSpace(lines[0]))
	}
	return nil
}

// installedDir は、install_tools が入れて今使っているバージョンのフォルダー。無ければ false。
func (i *installer) installedDir(name string) (string, bool) {
	record, err := readInstallRecord(i.packageDir(name))
	if err != nil || record.Source != SourceGkill || !isPlainFileName(record.Dir) {
		return "", false
	}
	return filepath.Join(i.packageDir(name), record.Dir), true
}

// bytesToDownload は、入れる・新しくするときに実際に取る大きさ。使い回せるファイル（reuseInstalledFile）は数えない。
// 状態を見るたびに何百 MB も読まないように、ここでは大きさだけを見る。
func (i *installer) bytesToDownload(name string, dist distribution) int64 {
	total := dist.downloadBytes()
	record, _ := readInstallRecord(i.packageDir(name))
	dir, ok := i.installedDir(name)
	if !ok || record.Version == dist.Version {
		return total
	}
	for _, a := range dist.Archives {
		if isPlainFileName(a.SaveAs) && hasRegularFile(filepath.Join(dir, a.SaveAs), a.Size) {
			total -= a.Size
		}
	}
	return total
}

func hasRegularFile(path string, size int64) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode().IsRegular() && info.Size() == size
}

// reuseInstalledFile は、今使っているバージョンに同じファイルがあれば destPath に置く。
// モデルを動かすプログラムだけが新しくなったときに、何百 MB もあるモデルを取り直さないため。
// ハードリンクにするので、保存容量も増えない（今までのバージョンのフォルダーを消しても、こちらは残る）。
// ダウンロードしたものと同じく、大きさと SHA-256 が表と一致したものだけを使う。
func (i *installer) reuseInstalledFile(name string, a archive, destPath string) bool {
	dir, ok := i.installedDir(name)
	if !ok {
		return false
	}
	sourcePath := filepath.Join(dir, a.SaveAs)
	if !hasRegularFile(sourcePath, a.Size) {
		return false
	}
	if err := os.Link(sourcePath, destPath); err != nil {
		if err := copyFile(sourcePath, destPath); err != nil {
			_ = os.Remove(destPath)
			return false
		}
	}
	if got, err := sha256OfFile(destPath); err != nil || !strings.EqualFold(got, a.SHA256) {
		_ = os.Remove(destPath)
		return false
	}
	return true
}

func copyFile(sourcePath string, destPath string) (err error) {
	source, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, source.Close()) }()
	return writeExtracted(source, destPath, 0o644)
}

func sha256OfFile(path string) (_ string, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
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
