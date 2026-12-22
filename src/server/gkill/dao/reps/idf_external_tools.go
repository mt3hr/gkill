package reps

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// サムネイルと互換動画が使う外部ツール（ffmpeg / ffprobe / vips）の入口。
//
// 場所は external_tools が決める（install_tools が入れたもの → PATH）。このパッケージの中で PATH を見たり、
// "ffmpeg" という名前のまま起動したりしないこと。install_tools で入れたものが使われなくなり、
// 「あるはずなのに動かない」がエラーも出さずに起きる（idf_ffmpeg_input_formats_test.go が検査する）。

// lookupExternalTool は外部ツールを探す。テストが差し替える。
var lookupExternalTool = external_tools.Lookup

func lookupFFMPEG() (external_tools.Tool, bool)  { return lookupExternalTool(external_tools.FFMPEG) }
func lookupFFPROBE() (external_tools.Tool, bool) { return lookupExternalTool(external_tools.FFPROBE) }

// lookupVIPS は libvips の CLI（vips）を探す。
// 静止画のサムネイルは、あればまず vips で作る（generateThumbJpeg。Go で読めて小さい画像は除く）。
// 無いのは失敗ではない（Go → ffmpeg の経路で作る）ので、マークにも積まない。
func lookupVIPS() (external_tools.Tool, bool) { return lookupExternalTool(external_tools.VIPS) }

// hasFFTools は、動画を扱うのに要る ffmpeg と ffprobe が両方あるかを返す。
func hasFFTools() bool {
	_, hasFFMPEG := lookupFFMPEG()
	_, hasFFPROBE := lookupFFPROBE()
	return hasFFMPEG && hasFFPROBE
}

// errFFToolsNotAvailable は ffmpeg / ffprobe が無くて、サムネイルや互換動画を作れないこと。
//
// これは「そのファイルが変換できない」ではなく「この環境では今どれも変換できない」なので、
// 恒久的な失敗のマーク（markThumbFailed・markCompatFailed）からは外す。マークを付けてしまうと ffmpeg が使えるようになっても
// 二度と生成されず、clear_cache thumb でキャッシュを丸ごと捨てるまで直らない。
//
// 本番で実際にそうなった。本番サービスは LocalSystem 起動でシステムのPATHしか見えず、
// ffmpeg は利用者のPATHにしか入っていなかったので、ブラウザで一覧を開いた1回で
// 動画1repぶん（百件規模）のマークが付き、以後 generate_thumb_cache を何度実行しても作られなくなった。
var errFFToolsNotAvailable = errors.New("ffmpeg/ffprobe not available")

// isToolMissingError は、外部ツールを起動できなかった理由が「実行ファイルが無い」かを返す。
// 探した直後に入れ替え・削除されるとここへ来る。ツールが起動して失敗したとき（*exec.ExitError）は false。
func isToolMissingError(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
}

var (
	thumbBackendsLoggedMu sync.Mutex
	thumbBackendsLogged   string
)

// logThumbBackends は、最初のサムネイル生成のときと、使えるツールが変わったときに、Info で1行残す。
//
// init() の時点では gkill_log がまだ開いていないので、ここまで遅らせる。
// サービスとして動かすとシステムの PATH しか見えず、利用者の PATH に入れた ffmpeg / vips は見えない
// （ffmpeg で実際にそうなった）。「見えていない」ことが失敗ではなく速度の差としてしか現れないので、
// ログで分かるようにする。
func logThumbBackends(ctx context.Context) {
	vips, hasVIPS := lookupVIPS()
	ffmpeg, hasFFMPEG := lookupFFMPEG()
	ffprobe, hasFFPROBE := lookupFFPROBE()
	state := vips.ID + "\n" + ffmpeg.ID + "\n" + ffprobe.ID + "\n"

	thumbBackendsLoggedMu.Lock()
	changed := thumbBackendsLogged != state
	thumbBackendsLogged = state
	thumbBackendsLoggedMu.Unlock()
	if changed {
		slog.Log(ctx, gkill_log.Info, "thumbnail backends detected", "vips", hasVIPS, "ffmpeg", hasFFMPEG, "ffprobe", hasFFPROBE, "ffmpeg_source", ffmpeg.Source, "vips_source", vips.Source)
	}
}

// failedMarkerValidSince は、失敗のマークが有効なのはいつから付いたものかを返す。ゼロなら、いつ付いたものでも有効。
//
// install_tools でツールを入れた日時より前に付いたマークは、今のツールでは試していない。
// 渡されたツールのうち、いちばん新しく入れた日時を見る。
// とくに、ffmpeg が無い間に一覧を開くと HEIC / BMP / TIFF にマークが付いていた（今は付けない）ので、
// 有効なままだと、入れた後もその画像だけサムネイルが作られない。
// やり直して失敗すれば新しい日時でマークが付き直すので、やり直しは入れるたびに1回で済む。
// 手動で PATH に置いたものは入れた日時が分からないので、マークはこれまでどおり全部有効にする。
func failedMarkerValidSince(lookups ...func() (external_tools.Tool, bool)) time.Time {
	validSince := time.Time{}
	for _, lookup := range lookups {
		tool, ok := lookup()
		// 時計が狂ったまま入れて未来の日時が残っていると、マークが付くそばから無効になり、毎回やり直してしまう
		if ok && !tool.InstalledAt.After(time.Now()) && tool.InstalledAt.After(validSince) {
			validSince = tool.InstalledAt
		}
	}
	return validSince
}

// thumbFailedMarkerValidSince は、サムネイルの失敗のマークの期限。
func thumbFailedMarkerValidSince() time.Time {
	return failedMarkerValidSince(lookupFFMPEG, lookupVIPS)
}

// compatFailedMarkerValidSince は、動画の変換の失敗のマークの期限。vips は動画の変換に使わないので見ない
// （vips を入れただけで、重い変換をやり直さない）。
func compatFailedMarkerValidSince() time.Time { return failedMarkerValidSince(lookupFFMPEG) }

func isFailedMarkerInForce(marker fs.FileInfo, validSince time.Time) bool {
	return validSince.IsZero() || !marker.ModTime().Before(validSince)
}

// hasFailedMarker は、markerPath に有効な失敗のマークがあるかを返す。
func hasFailedMarker(markerPath string, validSince time.Time) bool {
	info, err := os.Stat(markerPath)
	return err == nil && isFailedMarkerInForce(info, validSince)
}

// removeFailedMarker は、作れるようになったファイルに残っている古いマークを消す。無ければ何もしない。
func removeFailedMarker(markerPath string) {
	_ = os.Remove(markerPath)
}
