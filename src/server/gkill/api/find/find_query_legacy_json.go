package find

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// legacyUseFlagKeys は旧形式の FindQuery JSON が持っていた use_* フラグキー。
// サーバ既知の14個に加えて、クライアント専用の use_mi_sort_type / use_mi_check_state
// （値の mi_sort_type / mi_check_state は残す。フラグはどのコードからも読まれていない）も
// 削除対象に含める。移行後の JSON に use_* が一切残らないことで、
// クライアント側正規化の「レガシーキー検出 fast path」が使われるようにする。
var legacyUseFlagKeys = []string{
	"use_tags",
	"use_reps",
	"use_rep_types",
	"use_ids",
	"use_include_id",
	"use_words",
	"use_timeis",
	"use_timeis_tags",
	"use_calendar",
	"use_map",
	"use_playing",
	"use_update_time",
	"use_mi_board_name",
	"use_period_of_time",
	"use_mi_sort_type",
	"use_mi_check_state",
}

// MigrateLegacyFindQueryJSON は旧形式の FindQuery JSON を現行形式へ書き換える。
// 旧キー名のリネーム（calendar_start_date → calendar_start_time ほか）と、
// use_* フラグから null 判定への変換の2つを、この順で行う。
//
// JSON 全体を再帰スキャンし、use_* キーを1つ以上持つオブジェクトだけを変換するため、
// RYUU 設定のようにネストの奥に FindQuery を持つ JSON にもそのまま使える。何度かけても同じ結果になる。
//
// 変換規則:
//   - use_X=false → 対応する値フィールドを null にする（フィルタ未使用）
//   - use_X=true  → 値を維持する。配列系の値が null/欠落なら [] を、mi_board_name なら "" を
//     補って旧挙動（空指定=0件、空ボード名比較）を保つ
//   - use_timeis=false のときは timeis_tags も null にする
//     （旧ゲートは UseTimeIs && UseTimeIsTags の複合だったため）
//   - use_include_id / use_mi_sort_type / use_mi_check_state はキー削除のみ
//   - 最後に use_* キー自体を削除する
//
// リネーム規則:
//   - calendar_start_date → calendar_start_time
//   - calendar_end_date   → calendar_end_time
//
// リネームは use_* 変換より先に走る（use_* 変換が新キー名で値を探すため)。
// use_* を持たないオブジェクトも対象になる（use_* 移行済みの JSON には use_* が残っていないため）。
//
// 数値は json.Number のまま保持するため精度は失われない。
// 旧形式が見つからなければ raw をそのまま返す（changed=false）。
func MigrateLegacyFindQueryJSON(raw []byte) (migrated []byte, changed bool, err error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return raw, false, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	err = decoder.Decode(&value)
	if err != nil {
		return nil, false, err
	}

	changed = migrateLegacyFindQueryValue(value)
	if !changed {
		return raw, false, nil
	}

	buf := &bytes.Buffer{}
	encoder := json.NewEncoder(buf)
	encoder.SetEscapeHTML(false)
	err = encoder.Encode(value)
	if err != nil {
		return nil, false, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), true, nil
}

// migrateLegacyFindQueryValue は JSON 値を再帰スキャンし、
// use_* キーを持つオブジェクトを見つけしだい変換する。変換が起きたら true を返す。
func migrateLegacyFindQueryValue(value any) bool {
	changed := false
	switch typedValue := value.(type) {
	case map[string]any:
		// 先に旧キーをリネームする。use_* の変換は新キー名で値を探すため、
		// 順序を入れ替えると use_calendar=false が旧キーを捕まえられない。
		if renameLegacyCalendarKeys(typedValue) {
			changed = true
		}
		if hasLegacyUseFlagKey(typedValue) {
			migrateLegacyFindQueryObject(typedValue)
			changed = true
		}
		for _, child := range typedValue {
			if migrateLegacyFindQueryValue(child) {
				changed = true
			}
		}
	case []any:
		for _, child := range typedValue {
			if migrateLegacyFindQueryValue(child) {
				changed = true
			}
		}
	}
	return changed
}

// legacyCalendarKeyRenames は旧キー名から新キー名への対応。
// calendar_start_date / calendar_end_date は実体が時刻（*time.Time）で、
// 日単位に丸めているのは UI だけだったため calendar_start_time / calendar_end_time へリネームした。
// 互換は残さない方針（ADR-0806）なので、保存済みの JSON
// （保存済み検索条件・共有情報）を起動時に一度だけ書き換える。
var legacyCalendarKeyRenames = map[string]string{
	"calendar_start_date": "calendar_start_time",
	"calendar_end_date":   "calendar_end_time",
}

// renameLegacyCalendarKeys はオブジェクト1つぶんの旧キーを新キーへ移す。
// 新キーが既にあれば旧キーを捨てる（何度かけても同じ結果になる。両方並ぶのは変換が途中のものを再び変換するときだけ）。
// リネームが起きたら true を返す。
func renameLegacyCalendarKeys(obj map[string]any) bool {
	changed := false
	for oldKey, newKey := range legacyCalendarKeyRenames {
		value, exist := obj[oldKey]
		if !exist {
			continue
		}
		delete(obj, oldKey)
		if _, newExist := obj[newKey]; !newExist {
			obj[newKey] = value
		}
		changed = true
	}
	return changed
}

func hasLegacyUseFlagKey(obj map[string]any) bool {
	for _, key := range legacyUseFlagKeys {
		if _, exist := obj[key]; exist {
			return true
		}
	}
	return false
}

// legacyFlagValue はフラグキーの値を返す。
// bool 以外（null 等）は旧サーバの json.Unmarshal と同じく false 相当として扱う。
func legacyFlagValue(obj map[string]any, key string) (enabled bool, has bool) {
	value, exist := obj[key]
	if !exist {
		return false, false
	}
	boolValue, _ := value.(bool)
	return boolValue, true
}

// materializeLegacyArray は値が null/欠落の配列フィールドに [] を補う。
// use_X=true のとき「有効だが空指定」（=0件などの旧挙動）を新形式でも保存するため。
func materializeLegacyArray(obj map[string]any, key string) {
	if value, exist := obj[key]; !exist || value == nil {
		obj[key] = []any{}
	}
}

// migrateLegacyFindQueryObject は use_* キーを持つオブジェクト1つを新形式へ変換する。
func migrateLegacyFindQueryObject(obj map[string]any) {
	// 配列系グループ: use=false で null、use=true で null/欠落を [] にする。
	// hide_tags は触らない（サーバの適用ゲートが tags に従属するため挙動が変わらない。
	// クライアントは hide_tags を常に非nullで持つ）
	applyLegacyArrayGroup(obj, "use_words", "words", "not_words")
	applyLegacyArrayGroup(obj, "use_tags", "tags")
	applyLegacyArrayGroup(obj, "use_reps", "reps")
	applyLegacyArrayGroup(obj, "use_rep_types", "rep_types")
	applyLegacyArrayGroup(obj, "use_ids", "ids")

	// TimeIs グループ: 旧ゲートは UseTimeIs && UseTimeIsTags の複合。
	// use_timeis=false ならタグ側の値も null にして表現を揃える
	useTimeIs, hasUseTimeIs := legacyFlagValue(obj, "use_timeis")
	useTimeIsTags, hasUseTimeIsTags := legacyFlagValue(obj, "use_timeis_tags")
	if hasUseTimeIs {
		if useTimeIs {
			materializeLegacyArray(obj, "timeis_words")
			materializeLegacyArray(obj, "timeis_not_words")
		} else {
			obj["timeis_words"] = nil
			obj["timeis_not_words"] = nil
			obj["timeis_tags"] = nil
		}
	}
	if hasUseTimeIsTags && (useTimeIs || !hasUseTimeIs) {
		if useTimeIsTags {
			materializeLegacyArray(obj, "timeis_tags")
		} else {
			obj["timeis_tags"] = nil
		}
	}

	// use=false で値を null にするだけのグループ（値を補う必要はない）
	applyLegacyNullableGroup(obj, "use_calendar", "calendar_start_time", "calendar_end_time")
	applyLegacyNullableGroup(obj, "use_map", "map_radius", "map_latitude", "map_longitude")
	applyLegacyNullableGroup(obj, "use_update_time", "update_time")

	// Playing: 旧サーバは「use_playing=true かつ時刻ゼロ値/null は現在時刻」と解釈していた。
	// 新形式では表現できないため null のまま残す（保存済みデータでは実質未使用を確認済み）
	if usePlaying, has := legacyFlagValue(obj, "use_playing"); has {
		if usePlaying {
			if value, exist := obj["playing_time"]; !exist || value == nil {
				slog.Log(context.Background(), gkill_log.Warn, "旧形式FindQueryのuse_playing=trueかつplaying_time未指定を検出しました。「現在時刻」の意味は新形式で保存できないため、フィルタ未使用(null)として移行します")
				obj["playing_time"] = nil
			}
		} else {
			obj["playing_time"] = nil
		}
	}

	// Miボード名: use=true で値が null/欠落なら "" を補う（旧「空ボード名との等値比較」を保つ）
	if useMiBoardName, has := legacyFlagValue(obj, "use_mi_board_name"); has {
		if useMiBoardName {
			if value, exist := obj["mi_board_name"]; !exist || value == nil {
				obj["mi_board_name"] = ""
			}
		} else {
			obj["mi_board_name"] = nil
		}
	}

	// 時間帯: use=true では week_of_days のみ [] を補う（旧 nil→0件挙動を保つため。
	// 新形式では nil=曜日制限なし / []=0件 と意味が分かれるため）。start/end はそのまま
	if usePeriodOfTime, has := legacyFlagValue(obj, "use_period_of_time"); has {
		if usePeriodOfTime {
			materializeLegacyArray(obj, "period_of_time_week_of_days")
		} else {
			obj["period_of_time_start_time_second"] = nil
			obj["period_of_time_end_time_second"] = nil
			obj["period_of_time_week_of_days"] = nil
		}
	}

	// use_include_id / use_mi_sort_type / use_mi_check_state は対応する値の変換なし
	// （use_include_id はGo と TypeScript のどちらでも使われていない。mi_sort_type / mi_check_state の値は常時有効のまま残る）

	for _, key := range legacyUseFlagKeys {
		delete(obj, key)
	}
}

func applyLegacyArrayGroup(obj map[string]any, flagKey string, valueKeys ...string) {
	enabled, has := legacyFlagValue(obj, flagKey)
	if !has {
		return
	}
	for _, valueKey := range valueKeys {
		if enabled {
			materializeLegacyArray(obj, valueKey)
		} else {
			obj[valueKey] = nil
		}
	}
}

func applyLegacyNullableGroup(obj map[string]any, flagKey string, valueKeys ...string) {
	enabled, has := legacyFlagValue(obj, flagKey)
	if !has || enabled {
		return
	}
	for _, valueKey := range valueKeys {
		obj[valueKey] = nil
	}
}
