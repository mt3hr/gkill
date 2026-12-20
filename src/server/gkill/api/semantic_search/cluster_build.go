package semantic_search

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"maps"
	"math"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// 概念の木を作る。
//
//  1. 文を細かく分け（cluster_tree.go）、広い概念へまとめる（cluster_groups.go）
//  2. 画像を1枚ずつ、合う文の概念へ入れる。合うものの無い画像だけで、画像の概念を作る
//  3. 前の分類と比べて、同じ中身の概念には同じ ID を引き継ぐ
//  4. 名前を付ける（cluster_names.go）
//
// 画像を文の概念へ入れるには、概念ごとの代表の文を画像のモデルで計算したもの（bridge.go）が要る。
// 1 の後でしか代表の文が決まらないので、generate_semantic_cache は「作る → 代表の文を計算する → もう一度作る」の順に呼ぶ。
// 2回目は、文の分け方を変えずに 2 だけをやり直す。

// BuildResult は概念の分類を作った結果。
type BuildResult struct {
	// IsBuilt が false なら、今の分類のままでよかった（か、分けるには少なすぎた）
	IsBuilt bool
	// ClusterCount は概念の数（広い概念も含む）、TopCount はそのうちいちばん上の数
	ClusterCount int
	TopCount     int
	// TextCount と ImageCount は、今の分類を作ったときに使った文と画像の数
	TextCount  int
	ImageCount int
}

// 作り直すかを決める目安。数件増えるたびに作り直すと、概念が少しずつ動き続ける
const (
	clusterRebuildRatio    = 0.05
	clusterRebuildInterval = 7 * 24 * time.Hour
)

// clusterUnits は、分けるものの並び（vectors の番号・見分け・重みが同じ順に並ぶ）。
type clusterUnits struct {
	vectors *vectorStore
	indexes []int32
	keys    []textKey
	weights []float32
}

// clusterUnitsOf は members のうち、ベクトルのあるもの。モデルが無ければ空。
func (s *userState) clusterUnitsOf(sp space, members map[textKey]clusterMember) (clusterUnits, error) {
	units := clusterUnits{vectors: &vectorStore{}}
	modelVersion, isAvailable := modelVersionOf(sp)
	if !isAvailable {
		return units, nil
	}
	s.mu.Lock()
	vectors, err := s.openVectors(sp, modelVersion)
	if err != nil {
		s.mu.Unlock()
		return units, err
	}
	units.vectors = vectors.snapshot() // 分けるあいだロックを持たない
	s.mu.Unlock()
	for i := range int32(units.vectors.count()) {
		key := textKey(units.vectors.record(i)[:recordScaleOffset])
		if member, exist := members[key]; exist {
			units.indexes, units.keys, units.weights = append(units.indexes, i), append(units.keys, key), append(units.weights, member.weight)
		}
	}
	return units, nil
}

// sample は、中心を決めるのに使うものを選ぶ。返す番号は units の並びの番号。
func (u clusterUnits) sample() (clusterInput, []int) {
	sampled, weights := sampleForClusters(u.weights)
	input := clusterInput{dim: u.vectors.dim, weights: weights, vectors: make([]float32, len(sampled)*u.vectors.dim)}
	for n, i := range sampled {
		decodeRecord(input.vector(n), u.vectors.record(u.indexes[i]))
	}
	return input, sampled
}

// BuildClusters は概念の分類を作る。force でなければ、前に作ってからあまり変わっていないところは作り直さない。
func BuildClusters(ctx context.Context, userID string, repositories *reps.GkillRepositories, force bool) (BuildResult, error) {
	result := BuildResult{}
	if !IsEnabled() {
		return result, ErrDisabled
	}
	textVersion, isAvailable := ModelVersion()
	if !isAvailable {
		return result, nil
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return result, err
	}
	// 同時に2つ作っても無駄なので、先のものを待つ
	state.buildMu.Lock()
	defer state.buildMu.Unlock()
	members, err := state.readClusterMembers(ctx, repositories)
	if err != nil {
		return result, err
	}
	b := &clusterBuilder{members: members, now: time.Now(), replaced: map[string][]int32{}}
	b.generation = strconv.FormatInt(b.now.UnixMilli(), 16)
	if b.texts, err = state.clusterUnitsOf(spaceText, members[spaceText]); err != nil {
		return result, err
	}
	if b.images, err = state.clusterUnitsOf(spaceImage, members[spaceImage]); err != nil {
		return result, err
	}
	textCount, imageCount := len(b.texts.keys), len(b.images.keys)

	// モデルが変わっていても読む（文が同じなら、ID を引き継げる）
	b.previous, err = readClusterSet(filepath.Join(state.dir, clustersFileName))
	if err != nil && !errors.Is(err, errBrokenClusters) && !errors.Is(err, fs.ErrNotExist) {
		return result, err
	}
	state.mu.Lock()
	current, err := state.openClusters(ctx)
	if current != nil {
		b.set = current.withoutImages()
	}
	state.mu.Unlock()
	if err != nil {
		return result, err
	}
	if current == nil && textCount < 2*minClusterSize && imageCount < 2*minClusterSize {
		return result, nil
	}

	isTextBuilt := current == nil || force || current.needsRebuild(textCount, current.meta.VectorCount)
	if isTextBuilt {
		if err := b.buildTexts(ctx, textVersion); err != nil {
			return result, err
		}
	}
	isImageBuilt := false
	if imageVersion, isAvailable := ImageModelVersion(); isAvailable {
		bridge, mark, err := state.bridgeCenters(b.set)
		if err != nil {
			return result, err
		}
		// 代表の文がまだ1つも計算されていないあいだは、画像を入れない（全部が「どの文の概念にも合わない画像」になってしまう）
		isReady := mark != noBridgeMark || b.set.meta.TextLeafCount == 0
		if isReady && (isTextBuilt || current.meta.ImageModelVersion != imageVersion || current.meta.BridgeMark != mark ||
			current.needsRebuild(imageCount, current.meta.ImageVectorCount)) {
			isImageBuilt = true
			if err := b.buildImages(ctx, imageVersion, bridge, mark); err != nil {
				return result, err
			}
		}
	}
	if isTextBuilt || isImageBuilt {
		b.finish()
		if err := state.replaceClusters(b.set); err != nil {
			return result, err
		}
		result.IsBuilt, current = true, b.set
	}
	result.ClusterCount, result.TopCount = len(current.meta.Nodes), len(current.roots)
	result.TextCount, result.ImageCount = current.meta.VectorCount, current.meta.ImageVectorCount
	return result, nil
}

func (s *clusterSet) needsRebuild(count int, countAtBuild int) bool {
	changed := math.Abs(float64(count - countAtBuild))
	return changed > clusterRebuildRatio*float64(countAtBuild) || (changed != 0 && time.Since(s.meta.BuiltAt) > clusterRebuildInterval)
}

// withoutImages は、画像の分を除いたコピー。
func (s *clusterSet) withoutImages() *clusterSet {
	set := &clusterSet{
		path: s.path, meta: s.meta, mean: s.mean, leaves: s.leaves,
		assigned: make(map[textKey]assignment, len(s.assigned)), assignedFrom: map[space]assignedVectors{},
	}
	set.meta.Nodes = slices.Clone(s.meta.Nodes[:s.meta.TextNodeCount])
	set.meta.ImageModelVersion, set.meta.ImageVectorCount, set.meta.ImageDim, set.meta.ImageLeafCount, set.meta.BridgeMark = "", 0, 0, 0, ""
	for key, a := range s.assigned {
		if !a.isImage {
			set.assigned[key] = a
		}
	}
	set.index()
	return set
}

// replaceClusters は分類を書き出して、今のものと入れ替える。
func (s *userState) replaceClusters(set *clusterSet) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	set.path = filepath.Join(s.dir, clustersFileName)
	if err := set.write(); err != nil {
		return err
	}
	s.clusters, s.clustersStamp = set, stampOf(set.path)
	return s.dropStaleCustomNames(set)
}

type clusterBuilder struct {
	previous   *clusterSet
	set        *clusterSet
	members    map[space]map[textKey]clusterMember
	texts      clusterUnits
	images     clusterUnits
	now        time.Time
	generation string
	// replaced は、ID を引き継がなかった前の概念 → 中身の移った先の番号
	replaced map[string][]int32
}

func (b *clusterBuilder) buildTexts(ctx context.Context, modelVersion string) error {
	set := &clusterSet{
		assigned: make(map[textKey]assignment, len(b.texts.keys)), assignedFrom: map[space]assignedVectors{},
		meta: clusterMeta{ModelVersion: modelVersion, GroupingVersion: groupingVersion, VectorCount: len(b.texts.keys), Dim: b.texts.vectors.dim, Nodes: []clusterNode{}},
	}
	b.set = set
	if len(b.texts.keys) == 0 {
		set.meta.Dim = 0
	} else {
		sample, sampled := b.texts.sample()
		leaves, err := buildClusterLeaves(ctx, sample, len(b.texts.keys), maxLeafClusters, b.previousLabels(b.texts, sampled, false), nil)
		if err != nil {
			return err
		}
		set.mean = make([]float32, set.meta.Dim)
		if leaves != nil {
			set.mean, set.leaves, set.meta.MinSimilarity, set.meta.TextLeafCount = leaves.mean, leaves.centers, leaves.minSimilarity, leaves.count()
		}
		if err := set.assign(ctx, spaceText, b.texts.vectors, b.texts.indexes, false); err != nil {
			return err
		}
	}
	sizes := b.sizesOf(b.texts, 0, set.meta.TextLeafCount)
	b.addNodes(b.groupTexts(sizes), sizes, false)
	set.meta.TextNodeCount = len(set.meta.Nodes)
	b.inheritIDs(b.texts, 0, false)
	b.describe(b.texts, spaceText, 0)
	return nil
}

// groupTexts は、文の個別の概念の親を決める。前の分類があれば、そのまとまりを引き継ぐ。
func (b *clusterBuilder) groupTexts(sizes []float32) []int32 {
	set := b.set
	oldLeaves := b.oldTextLeaves(sizes)
	if oldLeaves != nil {
		isKept := map[int32]bool{noCluster: true}
		moved := b.previous.meta.MovedLeafCount
		for _, old := range oldLeaves {
			if isKept[old] { // 新しくできたか、前の1つが分かれた
				moved++
			}
			isKept[old] = true
		}
		for old := range int32(b.previous.meta.TextLeafCount) {
			if !isKept[old] {
				moved++
			}
		}
		hasGroups := b.previous.meta.TextNodeCount > b.previous.meta.TextLeafCount
		if hasGroups && b.previous.meta.GroupingVersion == groupingVersion && float64(moved) <= maxMovedLeafRatio*float64(len(sizes)) {
			set.meta.MovedLeafCount = moved
			return keptGroups(b.previous, oldLeaves, set.leaves, sizes, set.meta.Dim, set.meta.MinSimilarity)
		}
	}
	return groupClusters(set.leaves, sizes, set.meta.Dim, vocabularyFor(spaceText, set.meta.ModelVersion))
}

// oldTextLeaves は、文の個別の概念ごとに、中身の半分以上が入っていた前の個別の概念の番号を返す（無ければ noCluster）。前の分類が無ければ nil。
func (b *clusterBuilder) oldTextLeaves(sizes []float32) []int32 {
	if b.previous == nil {
		return nil
	}
	shared := make([]map[int32]float32, len(sizes))
	known := make([]float32, len(sizes))
	for i, key := range b.texts.keys {
		now := b.set.assigned[key].leaf
		before, exist := b.previous.assigned[key]
		if now == noCluster || !exist {
			continue
		}
		known[now] += b.texts.weights[i]
		if before.leaf == noCluster || int(before.leaf) >= b.previous.meta.TextLeafCount {
			continue
		}
		if shared[now] == nil {
			shared[now] = map[int32]float32{}
		}
		shared[now][before.leaf] += b.texts.weights[i]
	}
	oldLeaves := slices.Repeat([]int32{noCluster}, len(sizes))
	for now, weights := range shared {
		for before, weight := range weights {
			// 前からある文がほとんど無ければ、新しくできた概念とみなす
			if weight >= minInheritShare*known[now] && known[now] >= minKnownShare*sizes[now] && (oldLeaves[now] == noCluster || before < oldLeaves[now]) {
				oldLeaves[now] = before
			}
		}
	}
	return oldLeaves
}

const (
	// minImageGroupSimilarity より近ければ、画像だけの概念を、文の広い概念の中に置く
	minImageGroupSimilarity = 0.3
	// imagePriorWeight は、画像の平均に混ぜる、公開されている写真の平均の重み（枚数ぶん）
	imagePriorWeight = 50
)

func (b *clusterBuilder) buildImages(ctx context.Context, modelVersion string, bridge []float32, mark string) error {
	set, dim := b.set, b.images.vectors.dim
	set.meta.ImageModelVersion, set.meta.ImageVectorCount, set.meta.BridgeMark = modelVersion, len(b.images.keys), mark
	if len(b.images.keys) == 0 {
		return nil
	}
	set.meta.ImageDim = dim
	sample, _ := b.images.sample()
	set.imageMean = weightedMean(sample)
	if prior := imagePriorMean(dim); prior != nil {
		share := float32(imagePriorWeight) / float32(imagePriorWeight+len(b.images.keys))
		for d := range set.imageMean {
			set.imageMean[d] = (1-share)*set.imageMean[d] + share*prior[d]
		}
	}
	set.imageLeaves = make([]float32, set.meta.TextLeafCount*dim)
	copy(set.imageLeaves, bridge)
	if err := set.assign(ctx, spaceImage, b.images.vectors, b.images.indexes, false); err != nil {
		return err
	}

	// どの文の概念にも合わなかった画像だけで、画像の概念を作る
	rest := clusterUnits{vectors: b.images.vectors}
	for i, key := range b.images.keys {
		if set.assigned[key].leaf == noCluster {
			rest.indexes, rest.keys, rest.weights = append(rest.indexes, b.images.indexes[i]), append(rest.keys, key), append(rest.weights, b.images.weights[i])
		}
	}
	firstLeaf := len(set.meta.Nodes)
	if len(rest.keys) >= 2*minClusterSize {
		sample, sampled := rest.sample()
		leaves, err := buildClusterLeaves(ctx, sample, len(rest.keys), maxImageLeafClusters, b.previousLabels(rest, sampled, true), set.imageMean)
		if err != nil {
			return err
		}
		if leaves != nil {
			set.imageLeaves = append(set.imageLeaves, leaves.centers...)
			set.meta.ImageLeafCount, set.meta.ImageMinSimilarity = leaves.count(), leaves.minSimilarity
			if err := set.assign(ctx, spaceImage, rest.vectors, rest.indexes, false); err != nil {
				return err
			}
		}
	}
	b.scaleImageDistances()
	if err := set.assign(ctx, spaceImage, b.images.vectors, b.images.indexes, false); err != nil {
		return err
	}
	sizes := b.sizesOf(rest, firstLeaf, set.meta.ImageLeafCount)
	b.addNodes(b.placeImageLeaves(sizes), sizes, true)
	b.inheritIDs(b.images, firstLeaf, true)
	b.describe(b.images, spaceImage, firstLeaf)
	return nil
}

// placeImageLeaves は、画像だけの概念の親を決める。意味の近い文の広い概念があればその中へ、無ければ画像の概念どうしでまとめる。
func (b *clusterBuilder) placeImageLeaves(sizes []float32) []int32 {
	set, dim := b.set, b.set.meta.ImageDim
	centers := set.imageLeaves[set.meta.TextLeafCount*dim:]
	parents := slices.Repeat([]int32{noParent}, len(sizes))
	alone, aloneCenters, aloneSizes := []int{}, []float32{}, []float32{}
	for i := range sizes {
		center := centers[i*dim : (i+1)*dim]
		best := float32(minImageGroupSimilarity)
		for _, root := range set.roots {
			if len(set.children[root]) == 0 {
				continue
			}
			if of := set.imageCenterOf(root); of != nil {
				if similarity := semantic.Dot(center, of); similarity >= best {
					best, parents[i] = similarity, root
				}
			}
		}
		if parents[i] == noParent {
			alone, aloneCenters, aloneSizes = append(alone, i), append(aloneCenters, center...), append(aloneSizes, sizes[i])
		}
	}
	firstGroup := int32(set.meta.TextNodeCount + len(sizes))
	for n, parent := range groupClusters(aloneCenters, aloneSizes, dim, vocabularyFor(spaceImage, set.meta.ImageModelVersion)) {
		if parent != noParent { // groupClusters の番号は、渡したものの並びの後ろから始まる
			parent += firstGroup - int32(len(alone))
		}
		if n < len(alone) {
			parents[alone[n]] = parent
		} else {
			parents = append(parents, parent)
		}
	}
	return parents
}

// addNodes は、個別の概念と、それをまとめた広い概念を足す。parents は、並びの順の、親の概念の番号。
func (b *clusterBuilder) addNodes(parents []int32, leafSizes []float32, isImage bool) {
	set, first := b.set, len(b.set.meta.Nodes)
	for i, parent := range parents {
		node := clusterNode{Parent: parent, IsImage: isImage}
		if i < len(leafSizes) {
			node.Size = leafSizes[i]
		}
		set.meta.Nodes = append(set.meta.Nodes, node)
	}
	for i := range leafSizes {
		for parent := parents[i]; int(parent) >= first; parent = set.meta.Nodes[parent].Parent {
			set.meta.Nodes[parent].Size += leafSizes[i]
		}
	}
	set.index()
}

// sizesOf は、個別の概念ごとの重みの合計。
func (b *clusterBuilder) sizesOf(units clusterUnits, firstLeaf int, count int) []float32 {
	sizes := make([]float32, count)
	for i, key := range units.keys {
		if at := int(b.set.assigned[key].leaf) - firstLeaf; at >= 0 && at < count {
			sizes[at] += units.weights[i]
		}
	}
	return sizes
}

// previousLabels は、選んだものごとの、前の分類での個別の概念の番号。前の分類が無ければ nil。
func (b *clusterBuilder) previousLabels(units clusterUnits, sampled []int, isImage bool) []int32 {
	if b.previous == nil {
		return nil
	}
	labels := make([]int32, len(sampled))
	for n, i := range sampled {
		labels[n] = noCluster
		if a, exist := b.previous.assigned[units.keys[i]]; exist && a.leaf != noCluster && b.previous.meta.Nodes[a.leaf].IsImage == isImage {
			labels[n] = a.leaf
		}
	}
	return labels
}

// scaleImageDistances は、画像の遠さの平均と散らばりを、文のものに合わせる式を決める。
func (b *clusterBuilder) scaleImageDistances() {
	type spread struct{ count, sum, squares float64 }
	var text, bridged, image spread
	for _, a := range b.set.assigned {
		if a.leaf == noCluster {
			continue
		}
		of := &text
		if a.isImage {
			of = &image
			if int(a.leaf) < b.set.meta.TextLeafCount {
				of = &bridged
			}
		}
		d := float64(a.distance)
		of.count, of.sum, of.squares = of.count+1, of.sum+d, of.squares+d*d
	}
	statsOf := func(s spread) (mean float64, deviation float64) {
		mean = s.sum / s.count
		return mean, math.Sqrt(max(0, s.squares/s.count-mean*mean))
	}
	scale := func(s spread) distanceScale {
		if text.count < 2 || s.count < 2 {
			return distanceScale{}
		}
		textMean, textDeviation := statsOf(text)
		mean, deviation := statsOf(s)
		if deviation < 1e-6 || textDeviation < 1e-6 {
			return distanceScale{}
		}
		factor := textDeviation / deviation
		return distanceScale{Offset: float32(textMean - factor*mean), Factor: float32(factor)}
	}
	b.set.meta.BridgeScale, b.set.meta.ImageScale = scale(bridged), scale(image)
}

const (
	// minInheritShare 以上、中身が重なっている概念だけが、前の ID を引き継ぐ
	minInheritShare = 0.5
	// minKnownShare は、個別の概念が前からあったとみなすのに要る、前からある文の割合
	minKnownShare = 0.1
	// minReplacedShare 以上の中身が移った概念を「移った先」として残す
	minReplacedShare = 0.3
	maxReplacedInto  = 3
	// maxReplacedClusters は、無くなった概念を覚えておく数
	maxReplacedClusters = 2000
)

// inheritIDs は first 番から後ろの概念に ID を付ける。前の分類と中身が大きく重なるものには、前と同じ ID を付ける。
//
// 比べるのは、両方の分類にある文（画像）だけ。後から増えた記録が多くても、概念そのものが変わったことにはしない。
func (b *clusterBuilder) inheritIDs(units clusterUnits, first int, isImage bool) {
	set := b.set
	for i := first; i < len(set.meta.Nodes); i++ {
		set.meta.Nodes[i].ID = newClusterID(b.generation, i)
	}
	if b.previous == nil {
		return
	}
	// lineOf は、個別の概念と、それを含む広い概念
	lineOf := func(s *clusterSet, leaf int32) []int32 {
		if leaf == noCluster || s.meta.Nodes[leaf].IsImage != isImage {
			return nil
		}
		line := []int32{leaf}
		for _, ancestor := range s.ancestorsOf(leaf) {
			if s.meta.Nodes[ancestor].IsImage == isImage {
				line = append(line, ancestor)
			}
		}
		return line
	}
	type pair struct{ now, before int32 }
	shared, nowTotal, beforeTotal := map[pair]float32{}, map[int32]float32{}, map[int32]float32{}
	for i, key := range units.keys {
		before, exist := b.previous.assigned[key]
		if !exist {
			continue
		}
		nowLine, beforeLine := lineOf(set, set.assigned[key].leaf), lineOf(b.previous, before.leaf)
		for _, old := range beforeLine {
			beforeTotal[old] += units.weights[i]
		}
		for n, now := range nowLine {
			nowTotal[now] += units.weights[i]
			for o, old := range beforeLine {
				if (n == 0) == (o == 0) { // 個別の概念と広い概念は比べない
					shared[pair{now, old}] += units.weights[i]
				}
			}
		}
	}
	// 重なった量ではなく割合で比べる。量だと、中の概念は、それを含んでいた前の広い概念とも同じだけ重なる
	overlap := func(p pair) float32 { return shared[p] / max(nowTotal[p.now], beforeTotal[p.before]) }
	pairs := slices.Collect(maps.Keys(shared))
	slices.SortFunc(pairs, func(x, y pair) int {
		return cmp.Or(cmp.Compare(overlap(y), overlap(x)), cmp.Compare(shared[y], shared[x]), cmp.Compare(x.now, y.now), cmp.Compare(x.before, y.before))
	})
	bestOfNow, bestOfBefore := map[int32]int32{}, map[int32]int32{}
	for _, p := range pairs {
		if _, exist := bestOfNow[p.now]; !exist {
			bestOfNow[p.now] = p.before
		}
		if _, exist := bestOfBefore[p.before]; !exist {
			bestOfBefore[p.before] = p.now
		}
	}
	inherited := map[int32]bool{}
	for now, before := range bestOfNow {
		if bestOfBefore[before] == now && overlap(pair{now, before}) >= minInheritShare {
			set.meta.Nodes[now].ID = b.previous.meta.Nodes[before].ID
			inherited[before] = true
		}
	}
	for i, node := range b.previous.meta.Nodes {
		old := int32(i)
		if node.IsImage != isImage || inherited[old] {
			continue
		}
		b.replaced[node.ID] = nil
		for _, p := range pairs {
			if p.before == old && len(b.replaced[node.ID]) < maxReplacedInto && shared[p] >= minReplacedShare*beforeTotal[old] {
				b.replaced[node.ID] = append(b.replaced[node.ID], p.now)
			}
		}
	}
}

// describe は first 番から後ろの概念の、特徴語と名前を決める。
func (b *clusterBuilder) describe(units clusterUnits, sp space, first int) {
	set := b.set
	set.index()
	eachText := func(do func(node int32, key textKey, terms []string, weight float64)) {
		for i, key := range units.keys {
			leaf := set.assigned[key].leaf
			if int(leaf) < first {
				continue
			}
			add := func(key textKey, text string) {
				terms := termsOf(text)
				for node := leaf; int(node) >= first; node = set.meta.Nodes[node].Parent {
					do(node, key, terms, float64(units.weights[i]))
				}
			}
			member := b.members[sp][key]
			if member.text != "" {
				add(key, member.text)
			}
			for _, label := range member.labels {
				add(keyOfText(label), label)
			}
		}
	}
	counter := newTermCounter(len(set.meta.Nodes) - first)
	eachText(func(node int32, key textKey, terms []string, weight float64) {
		counter.add(int(node)-first, key, terms, weight)
	})
	// ほかの概念と比べて特徴を決めるので、同じ階層どうしで比べる
	levels := map[int][]int{}
	for i := first; i < len(set.meta.Nodes); i++ {
		level := -1
		if len(set.children[i]) != 0 {
			level = len(set.ancestorsOf(int32(i)))
		}
		levels[level] = append(levels[level], i-first)
	}
	for _, nodes := range levels {
		for n, terms := range counter.top(nodes) {
			set.meta.Nodes[first+nodes[n]].Terms = terms
		}
	}

	previous := map[string]clusterNode{}
	if b.previous != nil {
		for _, node := range b.previous.meta.Nodes {
			previous[node.ID] = node
		}
	}
	set.nameNodes(first, vocabularyFor(spaceText, set.meta.ModelVersion), vocabularyFor(spaceImage, set.meta.ImageModelVersion), previous)

	// 名前にした語は、含む文を全部覚える。一部だけだと、検索条件で絞ったときに、その語の文が残っていても見つからず、名前が変わる
	named := map[int32]*clusterTerm{}
	for i := first; i < len(set.meta.Nodes); i++ {
		node := &set.meta.Nodes[i]
		for t := range node.Terms {
			if node.NameTerm != "" && node.Terms[t].Term == node.NameTerm {
				node.Terms[t].Keys = nil
				named[int32(i)] = &node.Terms[t]
			}
		}
	}
	eachText(func(node int32, key textKey, terms []string, _ float64) {
		if term := named[node]; term != nil && slices.Contains(terms, term.Term) {
			term.Keys = append(term.Keys, key[:]...)
		}
	})
}

// finish は、作った日時と、無くなった概念の移った先を書き込む。
func (b *clusterBuilder) finish() {
	set := b.set
	set.meta.Generation, set.meta.BuiltAt = b.generation, b.now
	set.index()
	replaced := map[string][]string{}
	for id, into := range b.replaced {
		replaced[id] = []string{}
		for _, node := range into {
			replaced[id] = append(replaced[id], set.meta.Nodes[node].ID)
		}
	}
	if b.previous != nil {
		// 前から無かったものは、移った先がまた無くなっていれば、その先へつなぎ直す
		for _, id := range sortedKeys(b.previous.meta.Replaced) {
			if _, exist := replaced[id]; exist || len(replaced) >= maxReplacedClusters {
				continue
			}
			into := []string{}
			for _, next := range b.previous.meta.Replaced[id] {
				if _, exist := set.numbers[next]; exist {
					into = append(into, next)
				} else {
					into = append(into, replaced[next]...)
				}
			}
			slices.Sort(into)
			into = slices.Compact(into)
			replaced[id] = into[:min(len(into), maxReplacedInto)]
		}
	}
	set.meta.Replaced = replaced
}

const noBridgeMark = ""

// markOf は、キーの集まりの見分け。空なら noBridgeMark。
func markOf(keys []textKey) string {
	if len(keys) == 0 {
		return noBridgeMark
	}
	slices.SortFunc(keys, func(a, b textKey) int { return slices.Compare(a[:], b[:]) })
	hash := sha256.New()
	for _, key := range keys {
		hash.Write(key[:])
	}
	return hex.EncodeToString(hash.Sum(nil)[:8])
}
