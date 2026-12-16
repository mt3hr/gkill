package external_tools

// PackageFFMPEG は install_tools で入れるものの名前。ffmpeg と ffprobe は必ず組で入れる
// （動画のサムネイルも互換動画も、両方が揃わないと作れない）。
const PackageFFMPEG = "ffmpeg"

// PackageNames は install_tools が扱うものの並び（all はこの順に全部）。
var PackageNames = []string{PackageFFMPEG}

// packageOfTool はツール名 → それを含むもの。載っていないツール（vips）は PATH だけを見る。
var packageOfTool = map[string]string{
	FFMPEG:  PackageFFMPEG,
	FFPROBE: PackageFFMPEG,
}

// toolsOfPackage はものの名前 → 揃っていなければならないツール。
var toolsOfPackage = map[string][]string{
	PackageFFMPEG: {FFMPEG, FFPROBE},
}

// archive は配布元の zip 1本。
type archive struct {
	URL string
	// Size と SHA256 は配布元が公開している値。取った後に必ず照合する（合わなければ使わない）
	Size   int64
	SHA256 string
	Files  []archiveFile
}

// archiveFile は zip の中の1ファイルと、置くときの名前。
type archiveFile struct {
	// Entry は zip の中の名前（完全一致）。置く場所には使わないので、zip の中身で置き場所の外へは書けない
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
	// MinGlibc は、動かすのに要る glibc の版（Linux の配布物だけ）。足りない端末では、取る前にやめる
	MinGlibc string
	Archives []archive
}

func (d distribution) downloadBytes() int64 {
	total := int64(0)
	for _, a := range d.Archives {
		total += a.Size
	}
	return total
}

// ffmpegDistributions は GOOS/GOARCH → ffmpeg の配布物。
//
// 版を固定した URL と SHA-256 が公開されていて、zip なので標準ライブラリだけで開ける配布元を選んである。
// 「最新版」の URL は使わない（中身が変わると照合できず、ある日から入らなくなる）。
// 版を上げるときは URL・Size・SHA256（Linux は MinGlibc も）を揃えて直し、実際に install_tools で入れて、
// サムネイルだけでなく動画の変換まで確かめること（ffmpeg 9 では -vsync が無くなり、変換だけが全部失敗した）。
//
// どれも libx264 入り（GPL）。gkill の配布物には入れず、利用者の端末が配布元から直接取る。
// 表に無い環境（macOS・Linux の 32 ビット ARM など）は、版を固定して取れる配布元が見つからないので、
// 手で入れる方法を案内する。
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
