package semantic_search

import (
	"cmp"
	"context"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// clusterMember は、概念に分けるものの1つ（違う文1つか、違う画像1枚）。
type clusterMember struct {
	// labels は、画像の付いた記録のテキスト。画像そのものには語が無いので、特徴語はここから取る
	labels []string
	text   string
	weight float32
}

// readClusterMembers は、今の全部の記録から、概念に分けるものを集める。
//
// 同じ文は何回出てきても1つ。数字だけが違う文（自動の記録・通知など）や、1つのファイルから取り出した大量の部分は、
// それだけで分け方を決めてしまわないように重みを下げる。
func (s *userState) readClusterMembers(ctx context.Context, repositories *reps.GkillRepositories) (map[space]map[textKey]clusterMember, error) {
	texts, err := readAllTexts(ctx, repositories, nil)
	if err != nil {
		return nil, err
	}
	files, err := readFiles(ctx, repositories)
	if err != nil {
		return nil, err
	}
	members := map[space]map[textKey]clusterMember{spaceText: {}, spaceImage: {}}
	for _, text := range texts {
		members[spaceText][keyOfText(text.Text)] = clusterMember{text: text.Text}
	}
	shapes := map[string]int{}
	for _, member := range members[spaceText] {
		shapes[repeatedShape(member.text)]++
	}
	for key, member := range members[spaceText] {
		member.weight = float32(1 / math.Sqrt(float64(shapes[repeatedShape(member.text)])))
		members[spaceText][key] = member
	}

	attached, err := readAttachedTexts(ctx, repositories)
	if err != nil {
		return nil, err
	}
	labels := map[string][]string{}
	for _, text := range attached {
		labels[text.ID] = append(labels[text.ID], text.Text)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.openFiles(); err != nil {
		return nil, err
	}
	for i := range files {
		segments := s.files.records[files[i].ID].segments
		if len(segments) == 0 {
			continue
		}
		weight := float32(1 / math.Sqrt(float64(len(segments))))
		for _, segment := range segments {
			// ファイルの名前は、中身の概念を表すとは限らないので、分けるときは使わない
			if segment.isFileName() {
				continue
			}
			of := members[segment.target.space()]
			if _, exist := of[segment.key]; !exist {
				member := clusterMember{text: segment.excerpt, weight: weight}
				if segment.target == TargetImage {
					member.text, member.labels = "", labels[files[i].ID]
				}
				of[segment.key] = member
			}
		}
	}
	return members, nil
}

// keepClusterMembers は、指定した概念に属さない記録を candidates から除く。
// いくつも指定したときは、どれか1つに属せば残す。isAnd なら、どれか1つに属し、残りの概念の全部にも近い（eachClose）ものを残す。
// 1件の文が属する概念は近い1つか2つなので、全部に属することまで求めると、ほとんど残らない。
// centerDistances には、残った記録の、中心からの遠さを入れる（isAnd なら、指定した概念のうちいちばん遠いもの。近い順の先頭に、どの概念の中心にも近い記録が来る）。
// 返す ID は、今の分類に無かったもの（1つも無ければ StatusClusterNotFound。似た概念への読み替えも、条件を外した検索もしない。
// isAnd なら、1つでも無ければ StatusClusterNotFound。残りだけで絞ると、頼まれたより多くの記録が出てしまう）。
func (s *userState) keepClusterMembers(ctx context.Context, clusterIDs []string, isAnd bool, candidates map[string]candidate, sources textSources, centerDistances map[string]float64) (Status, []string, error) {
	for _, id := range clusterIDs {
		if err := checkClusterID(id); err != nil {
			return "", nil, err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.openFiles(); err != nil {
		return "", nil, err
	}
	set, err := s.openClusters(ctx)
	if err != nil {
		return "", nil, err
	}
	if set == nil {
		return statusWithoutClusters(), nil, nil
	}
	// wanted は個別の概念 → それを含む、指定された概念の番号（clusterIDs の添字）
	wanted, missing := map[int32][]int{}, []string{}
	for i, id := range clusterIDs {
		node, exist := set.nodeOf(id)
		if !exist {
			missing = append(missing, id)
			continue
		}
		for _, leaf := range set.leavesOf(node) {
			wanted[leaf] = append(wanted[leaf], i)
		}
	}
	if len(wanted) == 0 || (isAnd && len(missing) != 0) {
		return StatusClusterNotFound, missing, nil
	}
	wantedLeaves := slices.Sorted(maps.Keys(wanted))
	for id, c := range candidates {
		nearest := map[int]float64{} // 指定された概念の番号 → いちばん近い文（画像）の遠さ
		collect := func(leaf int32, distance float32) {
			for _, i := range wanted[leaf] {
				if of, exist := nearest[i]; !exist || float64(distance) < of {
					nearest[i] = float64(distance)
				}
			}
		}
		s.eachUnit(id, c, sources, func(u unit) {
			if u.segment != nil && u.segment.isFileName() {
				return
			}
			if a, isAssigned := set.assigned[u.key]; isAssigned {
				a.each(collect)
			}
		})
		if isAnd && len(nearest) != 0 && len(nearest) < len(clusterIDs) {
			s.eachUnit(id, c, sources, func(u unit) {
				if u.segment != nil && u.segment.isFileName() {
					return
				}
				if a, isAssigned := set.assigned[u.key]; isAssigned {
					set.eachClose(u.key, a, wantedLeaves, collect)
				}
			})
		}
		if len(nearest) == 0 || (isAnd && len(nearest) != len(clusterIDs)) {
			delete(candidates, id)
			continue
		}
		distances := slices.Collect(maps.Values(nearest))
		distance := slices.Min(distances)
		if isAnd {
			distance = slices.Max(distances)
		}
		centerDistances[id] = roundScore(float32(distance))
	}
	if len(candidates) == 0 {
		return StatusNoClusterMember, missing, nil
	}
	return StatusOK, missing, nil
}

// statusWithoutClusters は、分類を開けなかった理由。
func statusWithoutClusters() Status {
	if _, isAvailable := ModelVersion(); !isAvailable {
		return StatusModelUnavailable
	}
	return StatusClustersNotBuilt
}

// compareByTime は新しい順、同じなら ID 順。
func compareByTime(a, b *clusterRecord) int {
	return cmp.Or(b.relatedTime.Compare(a.relatedTime), strings.Compare(a.id, b.id))
}

func sortedKeys[K cmp.Ordered, V any](m map[K]V) []K {
	keys := make([]K, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
