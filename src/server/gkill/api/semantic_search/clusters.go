package semantic_search

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// ClusterSort は概念の並び順。
type ClusterSort string

const (
	// ClusterSortSize は、概念そのものの大きい順。検索条件を変えても並びが変わらない
	ClusterSortSize ClusterSort = "size"
	// ClusterSortCountDesc は記録の多い順、ClusterSortCountAsc は少ない順
	ClusterSortCountDesc ClusterSort = "count_desc"
	ClusterSortCountAsc  ClusterSort = "count_asc"
	// ClusterSortNewest は、主な期間の始まりが新しい順（最近になって出てきた概念）
	ClusterSortNewest ClusterSort = "newest"
	// ClusterSortFaded は、主な期間の終わりが古い順（昔だけの概念）
	ClusterSortFaded ClusterSort = "faded"
	// ClusterSortDistinctive は、期間の条件に合う記録に特に多い順
	ClusterSortDistinctive ClusterSort = "distinctive"
	// ClusterSortRelated は、RelatedTo の概念と関わりの深い順
	ClusterSortRelated ClusterSort = "related"
)

// ClusterSorts は使える並び順の全部。
var ClusterSorts = []ClusterSort{ClusterSortSize, ClusterSortCountDesc, ClusterSortCountAsc, ClusterSortNewest, ClusterSortFaded, ClusterSortDistinctive, ClusterSortRelated}

// ClusterOptions は概念の一覧の作り方。何も指定しなければ、いちばん上の概念。
type ClusterOptions struct {
	// ParentID があれば、その中の概念だけを返す
	ParentID string
	// ClusterIDs があれば、その概念だけを返す
	ClusterIDs []string
	// IsFlat は、階層にせず、いちばん細かい概念の全部を並べる
	IsFlat bool
	// Depth は、返す概念の中の概念を何階層まで付けるか。0 なら付けない
	Depth int
	// IsDetailed は、特徴語・タグ・期間なども調べる。false なら名前と件数だけ
	IsDetailed bool
	Sort       ClusterSort
	// RelatedTo は、関わりを調べる元の概念
	RelatedTo string
	// Contains があれば、名前か特徴語かタグにこの文字を含む概念を、どの階層からでも探す（大文字と小文字は区別しない）
	Contains string
	Offset   int
	Limit    int
	// TermCount・RepresentativeCount・PeripheralCount は、1つの概念について返す数
	TermCount           int
	RepresentativeCount int
	PeripheralCount     int
	// Baseline は、ClusterSortDistinctive で比べる相手（期間の条件を外した記録）
	Baseline iter.Seq[*reps.Kyou]
}

// ClusterSample は、概念に属する記録の例。
type ClusterSample struct {
	ID             string
	DataType       string
	RelatedTime    time.Time
	CenterDistance float64
	Text           MatchedText
	// SameTextCount は、同じ文（同じ画像）の記録の数（自分を含む）
	SameTextCount int
	located       locatedText
}

// ClusterRelation は、もう1つの概念との関わり。種類の違う根拠を1つの値に混ぜない。
type ClusterRelation struct {
	// Similarity は意味の近さ。比べられなければ nil
	Similarity *float64
	// IsSimilarityFromSamples は、画像だけの概念が混ざるので、代表の文を画像のモデルで計算して比べたか（文どうしの近さとは目盛りが違う）
	IsSimilarityFromSamples bool
	// SharedRecords は両方に属する記録の数（同じ記録の文と画像など）
	SharedRecords int
	// NearbyRecords は、もう1つの概念の記録の前後 CooccurrenceWindow にある、この概念の記録の数。NearbyDays はその日数
	NearbyRecords int
	NearbyDays    int
	// NearbyLift は、近くにある割合が、ほかの記録と比べて何倍か。1 なら偶然と同じ
	NearbyLift *float64
}

// CooccurrenceWindow は「近くにある」とみなす時間。
const CooccurrenceWindow = time.Hour

// Cluster は1つの概念。数・語・例・期間は、どれも渡された記録だけから作る。
type Cluster struct {
	ID       string
	ParentID string
	// Name は概念の名前。付けられる名前が無ければ空
	Name string
	// Path は、いちばん上の概念から親までの名前
	Path         []string
	IsUnassigned bool
	// ChildTotal は、すぐ下の概念のうち、記録のあるものの数
	ChildTotal int
	Children   []Cluster
	Terms      []string
	Tags       []string
	// RecordCount は記録の数、DistinctCount は違う文（違う画像）の数。差が大きければ、同じ内容のくり返し
	RecordCount   int
	DistinctCount int
	// ImageRecordCount は、画像（動画・音声を含む）でこの概念に入った記録の数
	ImageRecordCount int
	FirstTime        time.Time
	LastTime         time.Time
	// MainFrom と MainTo は、両端の1割ずつを除いた、主な期間
	MainFrom time.Time
	MainTo   time.Time
	// Lift は、期間の条件を外したときと比べて何倍の割合で出てくるか（ClusterSortDistinctive のときだけ）
	Lift            *float64
	Relation        *ClusterRelation
	Representatives []ClusterSample
	Peripherals     []ClusterSample

	node   int32
	leaves []int32
}

// ClusterList は概念の一覧。
type ClusterList struct {
	Status       Status
	Generation   string
	ModelVersion string
	BuiltAt      time.Time
	// Total は、絞り込んだ後・Offset と Limit で切る前の概念の数
	Total    int
	Clusters []Cluster
	// Unassigned は、どの概念からも遠い記録のまとまり。無ければ nil
	Unassigned *Cluster
	// Replaced は、指定された ID のうち今の分類に無いもの → 中身の多くが移った先の ID（無ければ空）
	Replaced map[string][]string
	// CandidateRecords は渡された記録の数、AssignedRecords は概念か未分類に入ったもの、PendingRecords はデータが未作成のもの。
	// 残りは、分けられる中身（文や画像）を持たない記録
	CandidateRecords int
	AssignedRecords  int
	PendingRecords   int
	// AddedRecords は、分類を作った後に足された文や画像を持つ記録の数（多ければ、作り直すと新しい概念が見つかるかもしれない）
	AddedRecords int
}

// clusterRecord は、渡された記録の1つと、その概念。
type clusterRecord struct {
	id          string
	dataType    string
	relatedTime time.Time
	// nearest は下の階層の番号 → いちばん中心に近い中身
	nearest map[int32]nearestUnit
}

type nearestUnit struct {
	distance float32
	isImage  bool
	located  locatedText
}

// ListClusters は、渡された記録にある概念を返す。
func ListClusters(ctx context.Context, userID string, repositories *reps.GkillRepositories, options ClusterOptions, kyous iter.Seq[*reps.Kyou]) (*ClusterList, error) {
	list := &ClusterList{Clusters: []Cluster{}}
	for _, id := range options.requestedIDs() {
		if err := checkClusterID(id); err != nil {
			return nil, err
		}
	}
	candidates := candidatesOf(kyous)
	list.CandidateRecords = len(candidates)
	if !IsEnabled() {
		list.Status = StatusDisabled
		return list, nil
	}
	state, err := stateOfUser(userID)
	if err != nil {
		return nil, err
	}
	b := &clusterListBuilder{options: options, list: list, candidates: candidates}
	// 開けないときは、文を読む前に返す（記録が多いと、読むだけで時間がかかる）
	state.mu.Lock()
	_, err = b.open(ctx, state)
	state.mu.Unlock()
	if err != nil || list.Status != "" {
		return list, err
	}
	if b.sources, err = state.resolveTexts(ctx, repositories, candidates); err != nil {
		return nil, err
	}
	if options.Sort == ClusterSortDistinctive && options.Baseline != nil {
		b.baseline = candidatesOf(options.Baseline)
		if b.baselineSources, err = state.resolveTexts(ctx, repositories, b.baseline); err != nil {
			return nil, err
		}
	}
	if options.IsDetailed || options.Contains != "" {
		if b.tags, err = readTagsOf(ctx, repositories, candidates); err != nil {
			return nil, err
		}
	}
	if err := b.collect(ctx, state); err != nil || list.Status != "" {
		return list, err
	}
	b.build()
	if err := b.readSamples(ctx, repositories); err != nil {
		return nil, err
	}
	list.Status = StatusOK
	if list.AssignedRecords == 0 {
		list.Status = StatusNoClusterMember
	}
	return list, nil
}

func (o ClusterOptions) requestedIDs() []string {
	ids := slices.Clone(o.ClusterIDs)
	for _, id := range []string{o.ParentID, o.RelatedTo} {
		if id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// readTagsOf は、渡された記録に付いているタグを読む。
func readTagsOf(ctx context.Context, repositories *reps.GkillRepositories, candidates map[string]candidate) (map[string][]string, error) {
	rows, err := repositories.TagReps.FindTags(ctx, &find.FindQuery{OnlyLatestData: true})
	if err != nil {
		return nil, fmt.Errorf("error at read tags for semantic clusters: %w", err)
	}
	tags := map[string][]string{}
	for i := range rows {
		id := rows[i].TargetID
		if _, exist := candidates[id]; exist && !rows[i].IsDeleted && !slices.Contains(tags[id], rows[i].Tag) {
			tags[id] = append(tags[id], rows[i].Tag)
		}
	}
	return tags, nil
}

type clusterListBuilder struct {
	options    ClusterOptions
	list       *ClusterList
	candidates map[string]candidate
	sources    textSources
	tags       map[string][]string

	// set は、開いたときの分類（中心・木・名前。所属の表はロックを持っているあいだだけ読む）
	set     clusterSet
	vectors map[space]*vectorStore
	records []*clusterRecord
	// byLeaf は個別の概念の番号 → その記録（新しい順）
	byLeaf map[int32][]*clusterRecord
	// visible は、渡された記録にある文
	visible map[textKey]struct{}

	// baseline は ClusterSortDistinctive で比べる相手、baselineCounts はその概念の番号ごとの記録の数
	baseline        map[string]candidate
	baselineSources textSources
	baselineCounts  map[int32]int
	baselineTotal   int

	// relatedNode は関わりを調べる元の概念、relatedIDs はその記録、relatedTimes はその時刻（Unix 秒。古い順）
	relatedNode  int32
	relatedIDs   map[string]struct{}
	relatedTimes []int64
	// isNearby は元の概念の記録の近くにある記録。nearbyTotal はその数、otherTotal は元の概念に属さない記録の数
	isNearby    map[string]bool
	nearbyTotal int
	otherTotal  int
}

// open は概念の分類を開く。開けないか、指定された概念が無ければ、list.Status に理由を入れる。mu を持った状態で呼ぶ。
func (b *clusterListBuilder) open(ctx context.Context, state *userState) (*clusterSet, error) {
	set, err := state.openClusters(ctx)
	if err != nil {
		return nil, err
	}
	b.list.Replaced = nil
	if set == nil {
		b.list.Status = statusWithoutClusters()
		return nil, nil
	}
	b.set = *set
	b.list.Generation, b.list.ModelVersion, b.list.BuiltAt = set.meta.Generation, set.meta.ModelVersion, set.meta.BuiltAt
	isFound := false
	for _, id := range b.options.requestedIDs() {
		if _, exist := set.nodeOf(id); exist {
			isFound = isFound || slices.Contains(b.options.ClusterIDs, id)
			continue
		}
		if b.list.Replaced == nil {
			b.list.Replaced = map[string][]string{}
		}
		b.list.Replaced[id] = append([]string{}, set.meta.Replaced[id]...)
		if id == b.options.ParentID || id == b.options.RelatedTo {
			b.list.Status = StatusClusterNotFound
		}
	}
	if len(b.options.ClusterIDs) != 0 && !isFound {
		b.list.Status = StatusClusterNotFound
	}
	return set, nil
}

// collect は、渡された記録がどの概念に属するかを調べる。
func (b *clusterListBuilder) collect(ctx context.Context, state *userState) error {
	state.mu.Lock()
	defer state.mu.Unlock()
	if err := state.openFiles(); err != nil {
		return err
	}
	// 文を読んでいるあいだに作り直されていることがあるので、開き直す
	set, err := b.open(ctx, state)
	if err != nil || b.list.Status != "" {
		return err
	}
	b.vectors = map[space]*vectorStore{}
	for sp, vectors := range state.vectors {
		b.vectors[sp] = vectors.snapshot()
	}
	relatedLeaves := map[int32]struct{}{}
	if b.options.RelatedTo != "" {
		b.relatedIDs = map[string]struct{}{}
		b.relatedNode, _ = set.nodeOf(b.options.RelatedTo)
		for _, leaf := range set.leavesOf(b.relatedNode) {
			relatedLeaves[leaf] = struct{}{}
		}
	}

	b.visible = map[textKey]struct{}{}
	_, hasImageModel := ImageModelVersion()
	for id, c := range b.candidates {
		record := &clusterRecord{id: id, dataType: c.dataType, relatedTime: c.relatedTime, nearest: map[int32]nearestUnit{}}
		isPending, isAdded := false, false
		isFilePending := state.eachUnit(id, c, b.sources, func(u unit) {
			if u.segment != nil && u.segment.isFileName() {
				return
			}
			b.visible[u.key] = struct{}{}
			a, isAssigned := set.assigned[u.key]
			if !isAssigned {
				isPending = isPending || set.dimOf(u.target.space()) != 0
				return
			}
			isAdded = isAdded || a.isAdded
			a.each(func(leaf int32, distance float32) {
				if _, isRelated := relatedLeaves[leaf]; isRelated {
					b.relatedIDs[id] = struct{}{}
				}
				if current, exist := record.nearest[leaf]; !exist || distance < current.distance {
					record.nearest[leaf] = nearestUnit{distance: distance, isImage: a.isImage, located: locatedText{key: u.key, segment: u.segment}}
				}
			})
		})
		if isPending || (isFilePending && (hasImageModel || !state.isMediaRecord(id, c))) {
			b.list.PendingRecords++
		}
		if isAdded {
			b.list.AddedRecords++
		}
		// 一部の文だけがどの概念からも遠い記録は、未分類に入れない
		if len(record.nearest) > 1 {
			delete(record.nearest, noCluster)
		}
		if len(record.nearest) != 0 {
			b.records = append(b.records, record)
		}
	}
	b.list.AssignedRecords = len(b.records)
	slices.SortFunc(b.records, compareByTime)
	b.countBaseline(state, set)
	b.countNearby()
	return nil
}

// countBaseline は、比べる相手の記録を概念ごとに数える。
func (b *clusterListBuilder) countBaseline(state *userState, set *clusterSet) {
	if b.baseline == nil {
		return
	}
	b.baselineCounts = map[int32]int{}
	for id, c := range b.baseline {
		nodes := map[int32]struct{}{}
		state.eachUnit(id, c, b.baselineSources, func(u unit) {
			a, isAssigned := set.assigned[u.key]
			if !isAssigned || (u.segment != nil && u.segment.isFileName()) {
				return
			}
			a.each(func(leaf int32, _ float32) {
				nodes[leaf] = struct{}{}
				if leaf != noCluster {
					for _, ancestor := range set.ancestorsOf(leaf) {
						nodes[ancestor] = struct{}{}
					}
				}
			})
		})
		if len(nodes) != 0 {
			b.baselineTotal++
		}
		for node := range nodes {
			b.baselineCounts[node]++
		}
	}
}

// countNearby は、関わりを調べる元の概念の記録の近くにある記録を数える。
func (b *clusterListBuilder) countNearby() {
	if b.relatedIDs == nil {
		return
	}
	for id := range b.relatedIDs {
		b.relatedTimes = append(b.relatedTimes, b.candidates[id].relatedTime.Unix())
	}
	slices.Sort(b.relatedTimes)
	b.isNearby = map[string]bool{}
	window := int64(CooccurrenceWindow / time.Second)
	for _, record := range b.records {
		if _, isRelated := b.relatedIDs[record.id]; isRelated {
			continue
		}
		b.otherTotal++
		at := record.relatedTime.Unix()
		if i, _ := slices.BinarySearch(b.relatedTimes, at-window); i < len(b.relatedTimes) && b.relatedTimes[i] <= at+window {
			b.isNearby[record.id] = true
			b.nearbyTotal++
		}
	}
}

// build は概念の並びを作る。
func (b *clusterListBuilder) build() {
	b.byLeaf = map[int32][]*clusterRecord{}
	for _, record := range b.records {
		for leaf := range record.nearest {
			b.byLeaf[leaf] = append(b.byLeaf[leaf], record)
		}
	}
	clusters := b.newClusters(b.selectNodes(), b.options.IsDetailed || b.options.Contains != "")
	if contains := strings.ToLower(strings.TrimSpace(b.options.Contains)); contains != "" {
		clusters = slices.DeleteFunc(clusters, func(c Cluster) bool {
			words := slices.Concat([]string{c.Name}, c.Terms, c.Tags)
			return !slices.ContainsFunc(words, func(word string) bool { return strings.Contains(strings.ToLower(word), contains) })
		})
	}
	if b.options.RelatedTo != "" {
		// 元の概念そのものと、それを含む概念は「別の」概念ではない
		clusters = slices.DeleteFunc(clusters, func(c Cluster) bool {
			return c.node == b.relatedNode || (b.relatedNode != noCluster && slices.Contains(b.set.ancestorsOf(b.relatedNode), c.node))
		})
	}
	b.sort(clusters)
	b.list.Total = len(clusters)
	clusters = clusters[min(b.options.Offset, len(clusters)):]
	if b.options.Limit > 0 {
		clusters = clusters[:min(b.options.Limit, len(clusters))]
	}
	for i := range clusters {
		b.addChildren(&clusters[i], b.options.Depth)
		b.addSamples(&clusters[i])
		if clusters[i].Terms = clusters[i].Terms[:min(len(clusters[i].Terms), b.options.TermCount)]; !b.options.IsDetailed {
			clusters[i].Terms, clusters[i].Tags = nil, nil
		}
	}
	b.list.Clusters = clusters

	isOverview := len(b.options.requestedIDs()) == 0 && b.options.Contains == ""
	if len(b.byLeaf[noCluster]) != 0 && (isOverview || slices.Contains(b.options.ClusterIDs, UnassignedClusterID)) {
		unassigned := b.newCluster(noCluster, b.options.IsDetailed)
		b.addSamples(&unassigned)
		b.list.Unassigned = &unassigned
	}
}

// selectNodes は、指定に合う概念の番号。
func (b *clusterListBuilder) selectNodes() []int32 {
	switch {
	case len(b.options.ClusterIDs) != 0:
		nodes := []int32{}
		for _, id := range b.options.ClusterIDs {
			if node, exist := b.set.nodeOf(id); exist && node != noCluster && !slices.Contains(nodes, node) {
				nodes = append(nodes, node)
			}
		}
		return nodes
	case b.options.ParentID != "":
		if node, _ := b.set.nodeOf(b.options.ParentID); node != noCluster {
			if b.options.IsFlat {
				return slices.DeleteFunc(b.set.leavesOf(node), func(leaf int32) bool { return leaf == node })
			}
			return b.set.children[node]
		}
		return nil
	case b.options.Contains != "" || b.options.IsFlat:
		nodes := []int32{}
		for node := range int32(len(b.set.meta.Nodes)) {
			if !b.options.IsFlat || len(b.set.children[node]) == 0 {
				nodes = append(nodes, node)
			}
		}
		return nodes
	}
	return b.set.roots
}

// newClusters は、記録のある概念だけを作る（空の概念を返すと、条件から外した記録の概念の名前が分かってしまう）。
func (b *clusterListBuilder) newClusters(nodes []int32, isDetailed bool) []Cluster {
	clusters := []Cluster{}
	for _, node := range nodes {
		if b.hasRecord(node) {
			clusters = append(clusters, b.newCluster(node, isDetailed))
		}
	}
	return clusters
}

func (b *clusterListBuilder) hasRecord(node int32) bool {
	return slices.ContainsFunc(b.set.leavesOf(node), func(leaf int32) bool { return len(b.byLeaf[leaf]) != 0 })
}

// addChildren は、中の概念を depth 階層まで付ける（名前と件数だけ）。
func (b *clusterListBuilder) addChildren(cluster *Cluster, depth int) {
	if depth <= 0 || cluster.ChildTotal == 0 {
		return
	}
	cluster.Children = b.newClusters(b.set.children[cluster.node], false)
	b.sort(cluster.Children)
	for i := range cluster.Children {
		b.addChildren(&cluster.Children[i], depth-1)
	}
}

// newCluster は、名前と件数を求める。isDetailed なら、期間・語・タグ・関わりも求める（例は後で足す）。
func (b *clusterListBuilder) newCluster(node int32, isDetailed bool) Cluster {
	cluster := Cluster{node: node, leaves: b.set.leavesOf(node), ID: b.set.idOf(node), IsUnassigned: node == noCluster, Path: []string{}}
	isVisible := func(key textKey) bool { _, isVisible := b.visible[key]; return isVisible }
	if node != noCluster {
		cluster.Name = b.set.nameOf(node, isVisible)
		for _, ancestor := range b.set.ancestorsOf(node) {
			cluster.ParentID = b.set.idOf(ancestor)
			cluster.Path = append(cluster.Path, b.set.nameOf(ancestor, isVisible))
		}
		for _, child := range b.set.children[node] {
			if b.hasRecord(child) {
				cluster.ChildTotal++
			}
		}
	}
	records := recordsOfLeaves(b.byLeaf, cluster.leaves)
	cluster.RecordCount = len(records)
	if baseline := b.baselineCounts[node]; baseline != 0 && len(records) != 0 {
		lift := (float64(len(records)) / float64(len(b.records))) / (float64(baseline) / float64(b.baselineTotal))
		cluster.Lift = &lift
	}
	if b.relatedIDs != nil {
		cluster.Relation = b.relationOf(records, node)
	}
	isByPeriod := b.options.Sort == ClusterSortNewest || b.options.Sort == ClusterSortFaded
	if !isDetailed && !isByPeriod {
		return cluster
	}
	times := make([]time.Time, len(records))
	for i, record := range records {
		times[len(records)-1-i] = record.relatedTime // records は新しい順
	}
	if n := len(times); n != 0 {
		cluster.FirstTime, cluster.LastTime = times[0], times[n-1]
		cluster.MainFrom, cluster.MainTo = times[n/10], times[n-1-n/10]
	}
	if !isDetailed {
		return cluster
	}
	distinct, tagCounts := map[textKey]struct{}{}, map[string]int{}
	for _, record := range records {
		hasImage := false
		for _, leaf := range cluster.leaves {
			if nearest, exist := record.nearest[leaf]; exist {
				distinct[nearest.located.key] = struct{}{}
				hasImage = hasImage || nearest.isImage
			}
		}
		if hasImage {
			cluster.ImageRecordCount++
		}
		for _, tag := range b.tags[record.id] {
			tagCounts[tag]++
		}
	}
	cluster.DistinctCount = len(distinct)
	if node != noCluster {
		cluster.Terms = visibleTerms(b.set.meta.Nodes[node].Terms, isVisible, maxTermsPerCluster)
	}
	cluster.Tags = topTags(tagCounts, len(records))
	return cluster
}

// relationOf は、元の概念との関わりを、根拠ごとに求める。
func (b *clusterListBuilder) relationOf(records []*clusterRecord, node int32) *ClusterRelation {
	relation := &ClusterRelation{}
	days, others := map[string]struct{}{}, 0
	for _, record := range records {
		if _, isRelated := b.relatedIDs[record.id]; isRelated {
			relation.SharedRecords++
			continue
		}
		others++
		if b.isNearby[record.id] {
			relation.NearbyRecords++
			days[record.relatedTime.Local().Format(time.DateOnly)] = struct{}{}
		}
	}
	relation.NearbyDays = len(days)
	if others != 0 && b.nearbyTotal != 0 {
		lift := (float64(relation.NearbyRecords) / float64(others)) / (float64(b.nearbyTotal) / float64(b.otherTotal))
		relation.NearbyLift = &lift
	}
	if node == noCluster || b.relatedNode == noCluster {
		return relation
	}
	compare := func(centerOf func(node int32) []float32, isFromSamples bool) bool {
		a, b := centerOf(node), centerOf(b.relatedNode)
		if a == nil || b == nil {
			return false
		}
		similarity := roundScore(semantic.Dot(a, b))
		relation.Similarity, relation.IsSimilarityFromSamples = &similarity, isFromSamples
		return true
	}
	if !compare(b.set.textCenterOf, false) {
		compare(b.set.imageCenterOf, true)
	}
	return relation
}

func recordsOfLeaves(byLeaf map[int32][]*clusterRecord, leaves []int32) []*clusterRecord {
	if len(leaves) == 1 {
		return byLeaf[leaves[0]]
	}
	seen := map[*clusterRecord]struct{}{}
	records := []*clusterRecord{}
	for _, leaf := range leaves {
		for _, record := range byLeaf[leaf] {
			if _, exist := seen[record]; !exist {
				seen[record] = struct{}{}
				records = append(records, record)
			}
		}
	}
	slices.SortFunc(records, compareByTime)
	return records
}

const (
	// maxTagsPerCluster は1つの概念について返すタグの数
	maxTagsPerCluster = 5
	// minTagShare より少ない割合の記録にしか付いていないタグは、その概念を表すとは言えない
	minTagShare = 0.1
)

func topTags(counts map[string]int, total int) []string {
	tags := []string{}
	for tag, count := range counts {
		if float64(count) >= minTagShare*float64(total) {
			tags = append(tags, tag)
		}
	}
	slices.SortFunc(tags, func(a, b string) int { return cmp.Or(cmp.Compare(counts[b], counts[a]), strings.Compare(a, b)) })
	return tags[:min(len(tags), maxTagsPerCluster)]
}

func (b *clusterListBuilder) sort(clusters []Cluster) {
	byCount := func(x, y Cluster) int {
		return cmp.Or(cmp.Compare(y.RecordCount, x.RecordCount), strings.Compare(x.ID, y.ID))
	}
	switch b.options.Sort {
	case ClusterSortSize:
		slices.SortFunc(clusters, func(x, y Cluster) int {
			return cmp.Or(cmp.Compare(b.set.meta.Nodes[y.node].Size, b.set.meta.Nodes[x.node].Size), strings.Compare(x.ID, y.ID))
		})
	case ClusterSortCountAsc:
		slices.SortFunc(clusters, func(x, y Cluster) int {
			return cmp.Or(cmp.Compare(x.RecordCount, y.RecordCount), strings.Compare(x.ID, y.ID))
		})
	case ClusterSortNewest:
		slices.SortFunc(clusters, func(x, y Cluster) int { return cmp.Or(y.MainFrom.Compare(x.MainFrom), byCount(x, y)) })
	case ClusterSortFaded:
		slices.SortFunc(clusters, func(x, y Cluster) int { return cmp.Or(x.MainTo.Compare(y.MainTo), byCount(x, y)) })
	case ClusterSortDistinctive:
		// 倍率だけで並べると、1件しか無い概念が上に来るので、件数も掛ける
		score := func(c Cluster) float64 {
			if c.Lift == nil || *c.Lift <= 0 {
				return math.Inf(-1)
			}
			return float64(c.RecordCount) * math.Log(*c.Lift)
		}
		slices.SortFunc(clusters, func(x, y Cluster) int { return cmp.Or(cmp.Compare(score(y), score(x)), byCount(x, y)) })
	default:
		slices.SortFunc(clusters, byCount)
		if b.options.Sort == ClusterSortRelated && b.relatedIDs != nil {
			sortByRelation(clusters)
		}
	}
}

// minRelationDays より少ない日数でしか近くに無かったものは、くり返し一緒に出てくるとは言えない。
const minRelationDays = 3

// sortByRelation は、根拠ごとの順位を合わせて並べる（種類の違う値を足さない）。
func sortByRelation(clusters []Cluster) {
	scores := map[string]float64{}
	// 値が 0 以下のものは、その根拠では関わりが無いとみなす
	rankBy := func(value func(r *ClusterRelation) float64) {
		ranked := slices.DeleteFunc(slices.Clone(clusters), func(c Cluster) bool { return value(c.Relation) <= 0 })
		slices.SortStableFunc(ranked, func(x, y Cluster) int { return cmp.Compare(value(y.Relation), value(x.Relation)) })
		for i, c := range ranked {
			scores[c.ID] += 1 / float64(fusionRankOffset+i+1)
		}
	}
	rankBy(func(r *ClusterRelation) float64 {
		if r.Similarity == nil {
			return 0
		}
		return *r.Similarity
	})
	rankBy(func(r *ClusterRelation) float64 { return float64(r.SharedRecords) })
	rankBy(func(r *ClusterRelation) float64 {
		if r.NearbyLift == nil || r.NearbyDays < minRelationDays {
			return 0
		}
		return *r.NearbyLift - 1
	})
	slices.SortStableFunc(clusters, func(x, y Cluster) int { return cmp.Compare(scores[y.ID], scores[x.ID]) })
}

const (
	// samplePoolSize は、例を選ぶときに比べる候補の数
	samplePoolSize = 60
	// sampleDiversity は、例どうしが似ないようにする強さ
	sampleDiversity = 0.5
)

// sampleOption は、例の候補。同じ文の記録は、新しいもの1つにまとめる。
type sampleOption struct {
	record  *clusterRecord
	nearest nearestUnit
	count   int
}

// addSamples は、例にする記録を選ぶ（文は readSamples がまとめて読む）。
func (b *clusterListBuilder) addSamples(cluster *Cluster) {
	if b.options.RepresentativeCount == 0 && b.options.PeripheralCount == 0 {
		return
	}
	options, positions := []sampleOption{}, map[textKey]int{}
	for _, record := range recordsOfLeaves(b.byLeaf, cluster.leaves) {
		for _, leaf := range cluster.leaves {
			nearest, exist := record.nearest[leaf]
			if !exist {
				continue
			}
			if at, isSeen := positions[nearest.located.key]; isSeen {
				options[at].count++
				continue
			}
			positions[nearest.located.key] = len(options)
			options = append(options, sampleOption{record: record, nearest: nearest, count: 1})
		}
	}
	slices.SortStableFunc(options, func(x, y sampleOption) int { return cmp.Compare(x.nearest.distance, y.nearest.distance) })
	isChosen := map[textKey]bool{}
	for _, option := range b.diverseSamples(options) {
		cluster.Representatives = append(cluster.Representatives, option.sample())
		isChosen[option.nearest.located.key] = true
	}
	for i := len(options) - 1; i >= 0 && len(cluster.Peripherals) < b.options.PeripheralCount; i-- {
		if !isChosen[options[i].nearest.located.key] {
			cluster.Peripherals = append(cluster.Peripherals, options[i].sample())
		}
	}
}

// diverseSamples は、中心に近いものの中から、似たものを避けて選ぶ。
func (b *clusterListBuilder) diverseSamples(options []sampleOption) []sampleOption {
	count := b.options.RepresentativeCount
	if count <= 0 {
		return nil
	}
	pool := options[:min(len(options), max(samplePoolSize, 4*count))]
	vectors, relevance := make([][]float32, len(pool)), make([]float64, len(pool))
	for i, option := range pool {
		relevance[i] = 1 - float64(option.nearest.distance)
		sp, mean := spaceText, b.set.mean
		if option.nearest.isImage {
			sp, mean = spaceImage, b.set.imageMean
		}
		if store := b.vectors[sp]; store != nil {
			if vector := store.vector(option.nearest.located.key); len(vector) != 0 && len(vector) == len(mean) {
				vectors[i] = make([]float32, len(vector))
				centerVector(vectors[i], vector, mean)
			}
		}
	}
	chosen := []sampleOption{}
	for _, i := range selectDiverse(relevance, func(x, y int) float64 {
		if vectors[x] == nil || len(vectors[x]) != len(vectors[y]) { // 文と画像は比べられない
			return 0
		}
		return float64(semantic.Dot(vectors[x], vectors[y]))
	}, sampleDiversity, count) {
		chosen = append(chosen, pool[i])
	}
	return chosen
}

func (o sampleOption) sample() ClusterSample {
	return ClusterSample{
		ID: o.record.id, DataType: o.record.dataType, RelatedTime: o.record.relatedTime,
		CenterDistance: roundScore(o.nearest.distance), SameTextCount: o.count, located: o.nearest.located,
	}
}

// readSamples は、例の記録の文を読む。
func (b *clusterListBuilder) readSamples(ctx context.Context, repositories *reps.GkillRepositories) error {
	samples := []*ClusterSample{}
	collect := func(cluster *Cluster) {
		for i := range cluster.Representatives {
			samples = append(samples, &cluster.Representatives[i])
		}
		for i := range cluster.Peripherals {
			samples = append(samples, &cluster.Peripherals[i])
		}
	}
	for i := range b.list.Clusters {
		collect(&b.list.Clusters[i])
	}
	if b.list.Unassigned != nil {
		collect(b.list.Unassigned)
	}
	// 1つの記録が、別々の文で2つの概念の例になることがあるので、重ならないように分けて読む
	for len(samples) != 0 {
		wanted, dataTypes := map[string]locatedText{}, map[string]string{}
		now, rest := []*ClusterSample{}, []*ClusterSample{}
		for _, sample := range samples {
			if current, exist := wanted[sample.ID]; exist && current.key != sample.located.key {
				rest = append(rest, sample)
				continue
			}
			wanted[sample.ID], dataTypes[sample.ID] = sample.located, sample.DataType
			now = append(now, sample)
		}
		texts, err := readLocatedTexts(ctx, repositories, wanted, dataTypes)
		if err != nil {
			return err
		}
		for _, sample := range now {
			sample.Text = texts[sample.ID]
		}
		samples = rest
	}
	return nil
}
