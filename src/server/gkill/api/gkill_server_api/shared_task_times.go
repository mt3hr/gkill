package gkill_server_api

// 「タスク時間のみ共有に含める」の共有から、日時のほかを取り除く処理。
// 画面で隠さずサーバで取り除く理由と、何を残すかは documents/adr/0719-time-only-share-is-redacted-on-server.md

import (
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

const (
	miDataTypePrefix       = "mi_"
	miReKyouDataTypePrefix = "mirekyou_"
	miCheckDataType        = miDataTypePrefix + "check"
	miCreateDataType       = miDataTypePrefix + "create"
)

// keepTaskKyous はタスク（Mi と MiReKyou）の行だけを残す。
func keepTaskKyous(kyous []reps.Kyou) []reps.Kyou {
	kept := make([]reps.Kyou, 0, len(kyous))
	for _, kyou := range kyous {
		if strings.HasPrefix(kyou.DataType, miDataTypePrefix) || strings.HasPrefix(kyou.DataType, miReKyouDataTypePrefix) {
			kept = append(kept, kyou)
		}
	}
	return kept
}

// redactBundleToTaskTimes は、タスクの日時だけを持つ新しい kyouBundle を作る。
//
// **元の値から消すのではなく、出してよい欄だけを新しい値へ入れる。** 消す書き方だと、
// Kyou や Mi に欄が増えたときに、その欄が共有ページへ出てしまい、誰も気づけない。
//
//   - 題名とボード名は title（「予定あり」）にする
//   - リポストタスクもふつうのタスクの形で返す。参照先の記録の ID を出さないため
//   - 済みかどうかは出さない。済ませた日時の行（mi_check）は、作成日時の行にする
//   - 型別データは最新のバージョンだけ。過去のバージョンには直す前の日時が入っている
func redactBundleToTaskTimes(bundle *kyouBundle, title string) *kyouBundle {
	taskTimes := map[string]reps.Mi{}
	addTask := func(mi reps.Mi) {
		if exist, ok := taskTimes[mi.ID]; ok && !mi.UpdateTime.After(exist.UpdateTime) {
			return
		}
		taskTimes[mi.ID] = reps.Mi{
			ID:                mi.ID,
			DataType:          miCreateDataType,
			CreateTime:        mi.CreateTime,
			UpdateTime:        mi.UpdateTime,
			Title:             title,
			BoardName:         title,
			LimitTime:         mi.LimitTime,
			EstimateStartTime: mi.EstimateStartTime,
			EstimateEndTime:   mi.EstimateEndTime,
		}
	}
	for _, mi := range bundle.Mis {
		addTask(mi)
	}
	for _, mirekyou := range bundle.MiReKyous {
		addTask(reps.Mi{
			ID:                mirekyou.ID,
			CreateTime:        mirekyou.CreateTime,
			UpdateTime:        mirekyou.UpdateTime,
			LimitTime:         mirekyou.LimitTime,
			EstimateStartTime: mirekyou.EstimateStartTime,
			EstimateEndTime:   mirekyou.EstimateEndTime,
		})
	}

	redacted := newKyouBundle()
	type rowKey struct{ id, dataType string }
	addedRows := map[rowKey]struct{}{}
	addedTasks := map[string]struct{}{}
	for _, kyou := range bundle.Kyous {
		task, ok := taskTimes[kyou.ID]
		if !ok {
			continue
		}
		row := reps.Kyou{
			ID:          kyou.ID,
			RelatedTime: kyou.RelatedTime,
			DataType:    kyou.DataType,
			CreateTime:  kyou.CreateTime,
			UpdateTime:  kyou.UpdateTime,
		}
		if suffix, isMiReKyou := strings.CutPrefix(kyou.DataType, miReKyouDataTypePrefix); isMiReKyou {
			row.DataType = miDataTypePrefix + suffix
		}
		if row.DataType == miCheckDataType {
			row.DataType = miCreateDataType
			row.RelatedTime = task.CreateTime
		}
		key := rowKey{id: row.ID, dataType: row.DataType}
		if _, exist := addedRows[key]; exist {
			continue
		}
		addedRows[key] = struct{}{}
		redacted.Kyous = append(redacted.Kyous, row)
		if _, exist := addedTasks[row.ID]; !exist {
			addedTasks[row.ID] = struct{}{}
			redacted.Mis = append(redacted.Mis, task)
		}
	}
	return redacted
}
