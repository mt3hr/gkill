package external_tools

import (
	"regexp"
	"slices"

	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// PackageFFMPEG は install_tools で入れるものの名前。ffmpeg と ffprobe は必ず組で入れる
// （動画のサムネイルも互換動画も、両方が揃わないと作れない）。
const PackageFFMPEG = "ffmpeg"

// PackageVIPS は静止画のサムネイルを速く作る vips（libvips の CLI）の名前。無くても Go と ffmpeg で作れる。
const PackageVIPS = "vips"

// PackageSemantic は意味検索のモデルの名前。実行ファイルではなく、gkill が自分で読むファイルの組。
const PackageSemantic = "semantic"

// PackageSemanticImage は、画像を意味で探すためのモデルと、それを動かすプログラム（llama.cpp）の名前。
// 900MB 近くあり、使うときのメモリも多いので、文の意味検索（PackageSemantic）とは別に入れる。
const PackageSemanticImage = "semantic_image"

// PackageNames は install_tools が扱うものの並び。all はこの全部を指す（gkill が使うものは、1つのコマンドで全部入る。ADR-1009）。
var PackageNames = []string{PackageFFMPEG, PackageVIPS, PackageSemantic, PackageSemanticImage}

// packageOfTool はツール名 → それを含むもの。載っていないツールは PATH だけを見る。
var packageOfTool = map[string]string{
	FFMPEG:  PackageFFMPEG,
	FFPROBE: PackageFFMPEG,
	VIPS:    PackageVIPS,
}

// toolsOfPackage はものの名前 → 揃っていなければならないツール。
var toolsOfPackage = map[string][]string{
	PackageFFMPEG: {FFMPEG, FFPROBE},
	PackageVIPS:   {VIPS},
}

// termuxPackages は、Termux のパッケージとして入れるもの → そのパッケージの名前。
// ここに無いもの（モデル）は、Termux でもほかの環境と同じに配布元から取る。
var termuxPackages = map[string]string{
	PackageFFMPEG: "ffmpeg",
	PackageVIPS:   "libvips",
}

// archive は配布元から取るファイル1本。zip なら Files を取り出し、そうでなければ SaveAs の名前でそのまま置く。
type archive struct {
	URL string
	// Size と SHA256 は配布元が公開している値。ダウンロード後に必ず比較する（一致しなければ使わない）
	Size   int64
	SHA256 string
	Files  []archiveFile
	// SaveAs は、zip でないファイルを置く名前（zip なら空）
	SaveAs string
	// Folder は、フォルダーの中のファイルをまとめて取り出す指定（部品の数が多いもの用）。zip なら Files も一緒に使える
	Folder *archiveFolder
}

// archiveFolder は zip か tar.gz の中の1つのフォルダー。その下の階層は取り出さない。
type archiveFolder struct {
	// Path はフォルダーの名前（いちばん上なら空）
	Path string
	// Wanted に名前が合うものだけを取り出す。名前は、区切りを含まないものに限る
	Wanted *regexp.Regexp
	IsTar  bool
	// Tool と ToolFile は、この中の実行ファイル
	Tool     string
	ToolFile string
}

// archiveFile は zip の中の1ファイルと、置くときの名前。
type archiveFile struct {
	// Entry は zip の中の名前（完全一致）。置く場所には使わないので、zip の中身で保存先の外に書き込まれることはない
	Entry string
	Name  string
	// Tool はこのファイルがどのツールか（ライセンス文などは空）
	Tool string
	// Optional は、zip に無くても失敗にしない
	Optional bool
}

// distribution は1つの環境向けの配布物。
type distribution struct {
	Version string
	// Origin は配布元（画面に出す）
	Origin string
	// MinGlibc は、動かすのに要る glibc のバージョン（Linux の配布物だけ）。足りない端末では、ダウンロードする前にやめる
	MinGlibc string
	Archives []archive
	// UsesProgramInPath は、動かすプログラムに、利用者が PATH に用意したものを使うか（installer.distribution が付ける）
	UsesProgramInPath bool
}

func (d distribution) downloadBytes() int64 {
	total := int64(0)
	for _, a := range d.Archives {
		total += a.Size
	}
	return total
}

// anyPlatform は、どの環境でも同じものを使う配布物のキー。
const anyPlatform = "any"

// distributionsOfPackages は、ものの名前 → GOOS/GOARCH（か anyPlatform）→ 配布物。
var distributionsOfPackages = map[string]map[string]distribution{
	PackageFFMPEG:        ffmpegDistributions,
	PackageVIPS:          vipsDistributions,
	PackageSemantic:      {anyPlatform: semanticDistribution},
	PackageSemanticImage: semanticImageDistributions,
}

// SemanticModelVersion は install_tools が入れるモデルのバージョン。作ったベクトルと一緒に保存される（SemanticModel.Version）。
// 変えると、利用者が作ったデータが全部作り直しになるので、モデルを本当に替えるときだけ変える。
const SemanticModelVersion = "ruri-v3-70m@07a8b0ab"

// semanticDistribution は意味検索のモデル（ruri-v3-70m。Apache-2.0。日本語向け）。
// URL はコミットで固定する（main を指すと、ファイルが差し替わった日からハッシュが一致しなくなる）。
var semanticDistribution = distribution{
	Version: SemanticModelVersion,
	Origin:  "https://huggingface.co/cl-nagoya/ruri-v3-70m",
	Archives: []archive{
		{
			URL:    "https://huggingface.co/cl-nagoya/ruri-v3-70m/resolve/07a8b0aba47d29d2ca21f89b915c1efe2c23d1cc/config.json",
			Size:   1323,
			SHA256: "f03b934538e46fc12a36067c17cb9e214c8ef0d89375293aa68c81bdc1f937ae",
			SaveAs: semantic.ConfigFileName,
		},
		{
			URL:    "https://huggingface.co/cl-nagoya/ruri-v3-70m/resolve/07a8b0aba47d29d2ca21f89b915c1efe2c23d1cc/tokenizer.model",
			Size:   1831879,
			SHA256: "008293028e1a9d9a1038d9b63d989a2319797dfeaa03f171093a57b33a3a8277",
			SaveAs: semantic.TokenizerFileName,
		},
		{
			URL:    "https://huggingface.co/cl-nagoya/ruri-v3-70m/resolve/07a8b0aba47d29d2ca21f89b915c1efe2c23d1cc/model.safetensors",
			Size:   280019040,
			SHA256: "c959b76a535eee838b1f1e6b8999ba513ef8d87a6f8c3534c50dcda1eb5f6a62",
			SaveAs: semantic.WeightsFileName,
		},
	},
}

// SemanticImageModelVersion は画像用のモデルのバージョン。SemanticModelVersion と同じく、モデルを本当に替えるときだけ変える
// （エンジンのバージョンは含めない。エンジンだけを新しくしても、作ったデータは使い続けられる）。
const SemanticImageModelVersion = "embeddinggemma-2-q8_0@6ea3e3a3"

const (
	// LlamaServer は、画像用のモデルと、GPU で計算するときの文用のモデルを動かすプログラム
	LlamaServer = "llama-server"

	semanticImageEngineVersion = "llama.cpp-b13505-vulkan"
	semanticImageModelFile     = "model.gguf"
	semanticImageProjectorFile = "projector.gguf"
)

// semanticImageModelArchives は画像用のモデル（EmbeddingGemma 2。Apache-2.0）。1つめが文と共通の部分、2つめが画像の部品。
var semanticImageModelArchives = []archive{
	{
		URL:    "https://huggingface.co/ggml-org/embeddinggemma-2-GGUF/resolve/6ea3e3a309d12a4779cfda98b8c19800d2d5da71/embeddinggemma-2-Q8_0.gguf",
		Size:   309855456,
		SHA256: "2188ac1deca4b77dffefd603c2776a9d76d9d74ec01841392982ebb840b09135",
		SaveAs: semanticImageModelFile,
	},
	{
		URL:    "https://huggingface.co/ggml-org/embeddinggemma-2-GGUF/resolve/6ea3e3a309d12a4779cfda98b8c19800d2d5da71/mmproj-embeddinggemma-2-Q8_0.gguf",
		Size:   554821056,
		SHA256: "0531309472a6bc6f4b146c3736eee7795ec9db1903c25490d3c937490cef6dd8",
		SaveAs: semanticImageProjectorFile,
	},
}

// packageLlamaServer は、文を GPU で計算するためのプログラム（llama.cpp）を置くフォルダーの名前。画像用のモデルを入れていない環境だけで使う
// （画像用のモデルには、同じプログラムが一緒に入っている）。文の意味検索（PackageSemantic）と一緒に入れて一緒に消すので、
// 利用者が選ぶもの（PackageNames）には入れない（ADR-0136）。
const packageLlamaServer = "llama_server"

// llamaServerDistributions は、環境ごとの llama.cpp（MIT。Vulkan 版。GPU があれば使え、無ければ CPU で動く。ADR-0130）。
//
// llama.cpp は CPU の種類ごとの部品（ggml-cpu-*）を持っていて、動かしたときに合うものを選ぶ
// （Windows の ARM64 だけは ggml-cpu.dll の1つ）。部品が多く、
// 環境で名前も違うので、使わない実行ファイルを除いたフォルダーごと取り出す。
var llamaServerDistributions = func() map[string]distribution {
	const release = "https://github.com/ggml-org/llama.cpp/releases/download/b13505/llama-b13505-bin-"
	windowsFiles := regexp.MustCompile(`^(llama-server(-impl)?\.(exe|dll)|llama(-common)?\.dll|ggml(-base|-vulkan|-cpu(-[a-z0-9.]+)?)?\.dll|mtmd\.dll|libomp.*\.dll|LICENSE.*)$`)
	linuxFiles := regexp.MustCompile(`^(llama-server|lib(llama(-common|-server-impl)?|ggml(-base|-cpu-[A-Za-z0-9._-]+)?|mtmd)\.so[.0-9]*|libggml-(vulkan|cpu[A-Za-z0-9._-]*)\.so|LICENSE.*)$`)
	windows := &archiveFolder{Wanted: windowsFiles, Tool: LlamaServer, ToolFile: "llama-server.exe"}
	linux := &archiveFolder{Path: "llama-b13505", IsTar: true, Wanted: linuxFiles, Tool: LlamaServer, ToolFile: "llama-server"}
	build := func(minGlibc string, engine archive) distribution {
		return distribution{Version: semanticImageEngineVersion, Origin: "https://github.com/ggml-org/llama.cpp", MinGlibc: minGlibc, Archives: []archive{engine}}
	}
	return map[string]distribution{
		"windows/amd64": build("", archive{URL: release + "win-vulkan-x64.zip", Size: 31038439, SHA256: "92d3b22e39e3a74b7b6c0dc9531e95d499f22b06cfadee9cbf142d1e90d9fb78", Folder: windows}),
		"windows/arm64": build("", archive{URL: release + "win-vulkan-arm64.zip", Size: 19222700, SHA256: "fce450ca82e0a62afa4f43528aee91c733a3fb97778ebc330b9d4315e070cba2", Folder: windows}),
		"linux/amd64":   build("2.34", archive{URL: release + "ubuntu-vulkan-x64.tar.gz", Size: 29359666, SHA256: "13ee745df986ee5ec902a4810038987e60a4c9a67465a09c9553552aaff1679c", Folder: linux}),
		// ビルドした環境が x64 より新しい
		"linux/arm64": build("2.38", archive{URL: release + "ubuntu-vulkan-arm64.tar.gz", Size: 24736395, SHA256: "6cd220921aec5d3fb68167a63503211e91605295f5bbfd4181ba0eadf96bc126", Folder: linux}),
	}
}()

// semanticImageDistributions は、画像用のモデルと、環境ごとの llama.cpp（llamaServerDistributions）の組。
//
// Termux（termuxPlatform）ではモデルだけを取り、プログラムは Termux のパッケージ（llama-cpp）で入れる。
// ここに無い環境でも、利用者が用意した llama-server が PATH にあれば、同じくモデルだけを取る（installer.distribution）。
var semanticImageDistributions = func() map[string]distribution {
	distributions := map[string]distribution{
		termuxPlatform: {Version: SemanticImageModelVersion, Origin: "https://huggingface.co/ggml-org/embeddinggemma-2-GGUF", Archives: semanticImageModelArchives},
	}
	for platform, engine := range llamaServerDistributions {
		distributions[platform] = distribution{
			Version:  SemanticImageModelVersion + engineVersionSeparator + engine.Version,
			Origin:   "https://huggingface.co/ggml-org/embeddinggemma-2-GGUF, " + engine.Origin,
			MinGlibc: engine.MinGlibc,
			Archives: slices.Concat(engine.Archives, semanticImageModelArchives),
		}
	}
	return distributions
}()

// termuxPlatform は Termux 向けの配布物のキー。
const termuxPlatform = "termux"

// engineVersionSeparator は、installed.json のバージョンの中で、モデルのバージョンとエンジンのバージョンを分ける文字。
const engineVersionSeparator = "+"

// vipsDistributions は GOOS/GOARCH → vips の配布物。
//
// libvips の公式の Windows 用ビルドには all 版と web 版がある。web 版を使う（ADR-1009）。
// gkill が読ませる形式での結果は同じで、大きさは半分ほど、GPL の部品も入っていない。HEIC はどちらも読めない
// （特許のため HEVC の部品が入っていない）ので、今までどおり ffmpeg で作る。
// Linux の公式の実行ファイルは無いので、OS のパッケージを案内する（sudo は gkill から実行しない）。
// バージョンを上げるときは、vipsThumbArgs（dao/reps）の引数のまま各形式のサムネイルを作れるかを確かめること。
var vipsDistributions = func() map[string]distribution {
	const version = "8.18.8"
	const release = "https://github.com/libvips/build-win64-mxe/releases/download/v" + version + "/vips-dev-"
	const folder = "vips-dev-8.18"
	wanted := regexp.MustCompile(`^(vips\.exe|[A-Za-z0-9_+.-]+\.dll)$`)
	windows := func(url string, size int64, sha256 string) distribution {
		return distribution{
			Version: version,
			Origin:  "https://github.com/libvips/build-win64-mxe",
			Archives: []archive{{
				URL: url, Size: size, SHA256: sha256,
				Folder: &archiveFolder{Path: folder + "/bin", Wanted: wanted, Tool: VIPS, ToolFile: "vips.exe"},
				Files:  []archiveFile{{Entry: folder + "/LICENSE", Name: "LICENSE"}},
			}},
		}
	}
	return map[string]distribution{
		"windows/amd64": windows(release+"x64-web-"+version+".zip", 11472086, "f3e9ea8bd1fe89934055263a3956db8092f535e2dedb0c222968b796291dc588"),
		"windows/arm64": windows(release+"arm64-web-"+version+".zip", 10605846, "c5c28ef75b3477640f5695a45e70163dc5a282b9d5cba26a0807975c2686be7a"),
	}
}()

// ffmpegDistributions は GOOS/GOARCH → ffmpeg の配布物。
//
// バージョンを固定した URL と SHA-256 が公開されていて、zip なので標準ライブラリだけで開ける配布元を選んである。
// 「最新版」の URL は使わない（中身が変わるとハッシュが一致せず、ある日からインストールできなくなる）。
// バージョンを上げるときは URL・Size・SHA256（Linux は MinGlibc も）を揃えて直し、実際に install_tools で入れて、
// サムネイルだけでなく動画の変換まで確かめること（ffmpeg 9 では -vsync が無くなり、変換だけが全部失敗した）。
//
// どれも libx264 入り（GPL）。gkill の配布物には入れず、利用者の端末が配布元から直接取る。
// 表に無い環境（macOS・Linux の 32 ビット ARM など）は、バージョンを固定してダウンロードできる配布元が見つからないので、
// 手動でインストールする方法を案内する。
var ffmpegDistributions = map[string]distribution{
	"windows/amd64": {
		Version: "9.1",
		Origin:  "https://github.com/GyanD/codexffmpeg",
		Archives: []archive{{
			URL:    "https://github.com/GyanD/codexffmpeg/releases/download/9.1/ffmpeg-9.1-essentials_build.zip",
			Size:   119467219,
			SHA256: "b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd",
			Files: []archiveFile{
				{Entry: "ffmpeg-9.1-essentials_build/bin/ffmpeg.exe", Name: "ffmpeg.exe", Tool: FFMPEG},
				{Entry: "ffmpeg-9.1-essentials_build/bin/ffprobe.exe", Name: "ffprobe.exe", Tool: FFPROBE},
				{Entry: "ffmpeg-9.1-essentials_build/LICENSE", Name: "LICENSE", Optional: true},
				{Entry: "ffmpeg-9.1-essentials_build/README.txt", Name: "README.txt", Optional: true},
			},
		}},
	},
	"linux/amd64": {
		Version:  "9.1",
		Origin:   "https://ffmpeg.martin-riedl.de",
		MinGlibc: "2.35",
		Archives: []archive{
			{
				URL:    "https://ffmpeg.martin-riedl.de/download/linux/amd64/1795205506_9.1/ffmpeg.zip",
				Size:   33573944,
				SHA256: "707d4fa675932cc310e39e1506ac9224049786119689e345fed1c453a8a0896e",
				Files:  []archiveFile{{Entry: "ffmpeg", Name: "ffmpeg", Tool: FFMPEG}},
			},
			{
				URL:    "https://ffmpeg.martin-riedl.de/download/linux/amd64/1795205506_9.1/ffprobe.zip",
				Size:   33467313,
				SHA256: "5e4c53c9c86d6371027efa83d62c2cea00e02ded0234d8cc952d06c9259e4b33",
				Files:  []archiveFile{{Entry: "ffprobe", Name: "ffprobe", Tool: FFPROBE}},
			},
		},
	},
	"linux/arm64": {
		Version:  "9.1",
		Origin:   "https://ffmpeg.martin-riedl.de",
		MinGlibc: "2.35",
		Archives: []archive{
			{
				URL:    "https://ffmpeg.martin-riedl.de/download/linux/arm64/1795204341_9.1/ffmpeg.zip",
				Size:   29002466,
				SHA256: "e42242dd20b01cf9fe6cff1902b6e5e72be07c2b551d95abc8f332cdb0ff7d86",
				Files:  []archiveFile{{Entry: "ffmpeg", Name: "ffmpeg", Tool: FFMPEG}},
			},
			{
				URL:    "https://ffmpeg.martin-riedl.de/download/linux/arm64/1795204341_9.1/ffprobe.zip",
				Size:   28892361,
				SHA256: "a1561aa2136bce9f51dac9b13be4480466a3031f82907d551619dcdc3b867ccc",
				Files:  []archiveFile{{Entry: "ffprobe", Name: "ffprobe", Tool: FFPROBE}},
			},
		},
	},
}
