package semantic_search

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 画像を文の概念へ入れるための部分。
//
// 文と画像は違うモデルで計算しているので、そのままでは比べられない。そこで、文の概念ごとに中心に近い文を数件だけ、
// 画像用のモデルでも計算しておき、その平均と画像を比べる。全部の文を2回計算しなくて済む。
// documents/adr/0124-concept-clusters.md

const (
	// spaceBridge は、文の概念の代表の文を、画像用のモデルで計算したもの。検索には使わないので spaces には入れない
	spaceBridge space = "b"
	// bridgeTextsPerCluster は、1つの文の概念について計算する文の数
	bridgeTextsPerCluster = 5
)

// BridgeModelVersion は、画像用のモデルで文を計算したときの版。画像のベクトルと同じ版にすると、保存先を見分けられない。
func BridgeModelVersion(imageModelVersion string) string { return imageModelVersion + "+text1" }

// IsBridgeModelVersion は、今の画像用のモデルで文を計算したときの版かを返す。
func IsBridgeModelVersion(modelVersion string) bool {
	current, isAvailable := ImageModelVersion()
	return isAvailable && modelVersion == BridgeModelVersion(current)
}

// PendingBridgeTexts は、画像を文の概念へ入れるために要る文のうち、まだ計算していないものを limit 件まで返す。
// 文の概念がまだ無ければ、0件を返す。
func PendingBridgeTexts(ctx context.Context, userID string, repositories *reps.GkillRepositories, modelVersion string, limit int) (pending []PendingText, total int, err error) {
	if !IsBridgeModelVersion(modelVersion) {
		return nil, 0, ErrModelVersionMismatch
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, 0, err
	}
	members, err := state.readClusterMembers(ctx, repositories)
	if err != nil {
		return nil, 0, err
	}
	state.mu.Lock()
	defer state.mu.Unlock()
	textSet, err := state.openClusters(ctx)
	if err != nil || textSet == nil {
		return nil, 0, err
	}
	store, err := state.openVectors(spaceBridge, modelVersion)
	if err != nil {
		return nil, 0, err
	}
	texts := textSet.bridgeTexts(members[spaceText])
	used := make(map[textKey]struct{}, len(texts))
	pending = []PendingText{}
	for _, key := range texts {
		used[key] = struct{}{}
		if store.has(key) {
			continue
		}
		if total++; len(pending) < limit {
			pending = append(pending, PendingText{Key: key.String(), Text: members[spaceText][key].text})
		}
	}
	_, err = store.sweep(used, time.Now())
	return pending, total, err
}

// bridgeTexts は、文の個別の概念ごとに、中心に近い文を選ぶ。数字だけが違う文は1つにする。
func (s *clusterSet) bridgeTexts(members map[textKey]clusterMember) []textKey {
	byLeaf := make([][]textKey, s.meta.TextLeafCount)
	for key, a := range s.assigned {
		// 後から足された文は使わない（足されるたびに代表が変わると、計算し直しになる）
		if _, exist := members[key]; exist && a.leaf != noCluster && !a.isImage && !a.isAdded {
			byLeaf[a.leaf] = append(byLeaf[a.leaf], key)
		}
	}
	selected := []textKey{}
	for _, keys := range byLeaf {
		slices.SortFunc(keys, func(a, b textKey) int {
			return cmp.Or(cmp.Compare(s.assigned[a].distance, s.assigned[b].distance), slices.Compare(a[:], b[:]))
		})
		shapes := map[string]struct{}{}
		for _, key := range keys {
			if len(shapes) == bridgeTextsPerCluster {
				break
			}
			shape := repeatedShape(members[key].text)
			if _, exist := shapes[shape]; !exist {
				shapes[shape] = struct{}{}
				selected = append(selected, key)
			}
		}
	}
	return selected
}

// bridgeCenters は、文の個別の概念ごとの、画像用のモデルでの向きを並べたもの（計算した文の無い概念は全部 0）と、使った文の見分け。
func (s *userState) bridgeCenters(set *clusterSet) ([]float32, string, error) {
	imageModelVersion, isAvailable := ImageModelVersion()
	if !isAvailable {
		return nil, "", nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	store, err := s.openVectors(spaceBridge, BridgeModelVersion(imageModelVersion))
	if err != nil {
		return nil, "", err
	}
	dim, used := store.dim, []textKey{}
	centers := make([]float32, set.meta.TextLeafCount*dim)
	hasCenter := make([]bool, set.meta.TextLeafCount)
	for i := range int32(store.count()) {
		key := textKey(store.record(i)[:recordScaleOffset])
		a, isAssigned := set.assigned[key]
		if !isAssigned || a.leaf == noCluster || a.isImage {
			continue
		}
		used, hasCenter[a.leaf] = append(used, key), true
		center := centers[int(a.leaf)*dim : (int(a.leaf)+1)*dim]
		for d, v := range store.vector(key) {
			center[d] += v
		}
	}
	// 文どうしに共通する向きを引いて、中身の違いだけを比べる。画像のほうも、画像の平均を引いてある
	mean, count := make([]float32, dim), float32(0)
	each := func(do func(center []float32)) {
		for leaf, has := range hasCenter {
			if has {
				do(centers[leaf*dim : (leaf+1)*dim])
			}
		}
	}
	each(func(center []float32) {
		normalize(center)
		count++
		for d, v := range center {
			mean[d] += v
		}
	})
	if count > 1 {
		each(func(center []float32) {
			for d := range center {
				center[d] -= mean[d] / count
			}
			normalize(center)
		})
	}
	return centers, markOf(used), nil
}
